package server

import (
	"cmp"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"headnode/protocol"
)

// The routes of tunnels between hosts (protocol.md §1, D-77). None of them is admin-only:
// the rules are the ones of a shell, which can() answers.

// tunnelView is a tunnel as the page shows it.
type tunnelView struct {
	ID            int64  `json:"id"`
	SrcHost       string `json:"src_host"`
	SrcName       string `json:"src_name"`
	SrcPort       int    `json:"src_port"`
	DstHost       string `json:"dst_host"`
	DstName       string `json:"dst_name"`
	DstPort       int    `json:"dst_port"`
	CreatedBy     int64  `json:"created_by"`
	CreatedByName string `json:"created_by_name"`
	Note          string `json:"note"`
	// nil (null) = never expires.
	ExpiresAt *time.Time `json:"expires_at"`
	CreatedAt time.Time  `json:"created_at"`
	State     string     `json:"state"`  // enabled, stopped_at_host or disabled: what is stored
	Reason    string     `json:"reason"` // for the last two
	// What it is doing now: Status is a word (active, waiting, error, stopped_at_host,
	// disabled, expired), StatusText what to say (`waiting for db-01`, `error: bind: ...`).
	Status      string     `json:"status"`
	StatusText  string     `json:"status_text"`
	Connections int        `json:"connections"`
	Since       *time.Time `json:"since"` // when it came up, only while it is active
	// Whether the person asking may delete, enable and change the note: its creator, or an administrator.
	CanChange bool `json:"can_change"`
}

func (s *Server) tunnelView(u user, t tunnelRow) tunnelView {
	v := tunnelView{
		ID: t.ID, SrcHost: t.SrcID, SrcName: s.hostLabel(t.SrcID), SrcPort: t.SrcPort,
		DstHost: t.DstID, DstName: s.hostLabel(t.DstID), DstPort: t.DstPort,
		CreatedBy: t.CreatedBy, Note: t.Note, State: t.State, Reason: t.Reason,
		CreatedAt: time.Unix(t.CreatedAt, 0).UTC(),
		CanChange: u.IsAdmin || u.ID == t.CreatedBy,
	}
	if t.ExpiresAt.Valid {
		at := time.Unix(t.ExpiresAt.Int64, 0).UTC()
		v.ExpiresAt = &at
	}
	if err := s.db.QueryRow(`SELECT username FROM users WHERE id = ?`, t.CreatedBy).Scan(&v.CreatedByName); err != nil {
		v.CreatedByName = "(deleted user)"
	}
	var since *time.Time
	v.Status, v.StatusText, v.Connections, since = s.tunnels.status(t)
	if since != nil {
		at := since.UTC()
		v.Since = &at
	}
	return v
}

// canSeeTunnel: anyone who may open a shell on one of the two hosts (D-77).
func (s *Server) canSeeTunnel(u user, t tunnelRow) (bool, error) {
	for _, id := range []string{t.SrcID, t.DstID} {
		allowed, err := s.can(u, id, actionShell)
		if err != nil || allowed {
			return allowed, err
		}
	}
	return false, nil
}

// requireTunnel loads the tunnel of the path and answers 404 when there is none or the user
// may not see it (the same answer for both, D-24). With change it also answers 403 to anyone
// but its creator and an administrator.
func (s *Server) requireTunnel(w http.ResponseWriter, r *http.Request, change bool) (tunnelRow, bool) {
	u := currentUser(r)
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusNotFound, "tunnel not found")
		return tunnelRow{}, false
	}
	t, found, err := s.loadTunnel(id)
	if err != nil {
		internalError(w, "load tunnel", err)
		return tunnelRow{}, false
	}
	visible := false
	if found {
		if visible, err = s.canSeeTunnel(u, t); err != nil {
			internalError(w, "check permission", err)
			return tunnelRow{}, false
		}
	}
	if !found || !visible {
		writeError(w, http.StatusNotFound, "tunnel not found")
		return tunnelRow{}, false
	}
	if change && !u.IsAdmin && u.ID != t.CreatedBy {
		writeError(w, http.StatusForbidden, "only the person who made a tunnel, or an administrator, may change it")
		return tunnelRow{}, false
	}
	return t, true
}

// GET /api/tunnels[?host=ID]
func (s *Server) handleListTunnels(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	hostID := r.URL.Query().Get("host")

	rows, err := s.loadTunnels("")
	if err != nil {
		internalError(w, "list tunnels", err)
		return
	}
	views := []tunnelView{} // not nil, so an empty list is [] and not null
	for _, t := range rows {
		if hostID != "" && t.SrcID != hostID && t.DstID != hostID {
			continue
		}
		visible, err := s.canSeeTunnel(u, t)
		if err != nil {
			internalError(w, "check permission", err)
			return
		}
		if visible {
			views = append(views, s.tunnelView(u, t))
		}
	}
	forwards, err := s.hnctlForwards(u, hostID)
	if err != nil {
		internalError(w, "list forwards", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tunnels": views, "forwards": forwards})
}

// expiryChoices are the lifetimes the dialog offers; "" is the default.
var expiryChoices = map[string]time.Duration{
	"1h": time.Hour, "8h": 8 * time.Hour, "1d": 24 * time.Hour, "7d": 7 * 24 * time.Hour, "never": 0,
}

func resolveExpiry(expiresIn string, now time.Time) (norm string, expires sql.NullInt64, ok bool) {
	if expiresIn == "" {
		expiresIn = "8h"
	}
	lifetime, known := expiryChoices[expiresIn]
	if !known {
		return "", sql.NullInt64{}, false
	}
	if lifetime > 0 {
		expires = sql.NullInt64{Int64: now.Add(lifetime).Unix(), Valid: true}
	}
	return expiresIn, expires, true
}

// validNote checks the optional note of a tunnel: at most maxTunnelNote characters and no
// control characters (it is shown in a table, so a newline in it would break the row).
func validNote(note string) bool {
	return utf8.RuneCountInString(note) <= maxTunnelNote && !strings.ContainsFunc(note, unicode.IsControl)
}

func validPort(port int) bool { return port >= 1 && port <= 65535 }

// POST /api/tunnels
func (s *Server) handleCreateTunnel(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var req struct {
		SrcHost   string `json:"src_host"`
		SrcPort   int    `json:"src_port"`
		DstHost   string `json:"dst_host"`
		DstPort   int    `json:"dst_port"`
		ExpiresIn string `json:"expires_in"`
		Note      string `json:"note"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	req.Note = strings.TrimSpace(req.Note)
	expiresIn, expires, knownExpiry := resolveExpiry(req.ExpiresIn, time.Now())
	switch {
	case req.SrcHost == "" || req.DstHost == "":
		writeError(w, http.StatusBadRequest, "src_host and dst_host are required")
		return
	case req.SrcHost == req.DstHost:
		// A program on the host can use the port directly.
		writeError(w, http.StatusBadRequest, "the two ends must be two different hosts")
		return
	case !validPort(req.SrcPort) || !validPort(req.DstPort):
		writeError(w, http.StatusBadRequest, "ports must be numbers from 1 to 65535")
		return
	case !knownExpiry:
		writeError(w, http.StatusBadRequest, "expires_in must be 1h, 8h, 1d, 7d or never")
		return
	case !validNote(req.Note):
		writeError(w, http.StatusBadRequest, fmt.Sprintf("the note may have at most %d characters and no control characters", maxTunnelNote))
		return
	}

	// The role of a shell on both hosts (D-77). A host the user may not see is "not found".
	for _, id := range []string{req.SrcHost, req.DstHost} {
		if !s.requireHostAction(w, u, id, actionShell, "you do not have permission to open a tunnel on this host") {
			return
		}
	}
	// What the server last heard the agent say, online or not: an old agent is told to
	// update and never asked for a session it cannot serve.
	for _, id := range []string{req.SrcHost, req.DstHost} {
		var version string
		if err := s.db.QueryRow(`SELECT version FROM agents WHERE id = ?`, id).Scan(&version); err != nil {
			internalError(w, "look up host", err)
			return
		}
		if !supportsTunnels(version) {
			writeError(w, http.StatusBadRequest, "the agent on "+s.hostLabel(id)+" is older than "+tunnelAgentFrom+": update it (sudo headnode update on the host)")
			return
		}
	}

	// The agent allows 20 listeners and one per port: say so here instead of letting a
	// tunnel be made that can only fail.
	var onSource, samePort int
	if err := s.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(src_port = ?), 0) FROM tunnels WHERE src_agent_id = ?`, req.SrcPort, req.SrcHost).Scan(&onSource, &samePort); err != nil {
		internalError(w, "count tunnels", err)
		return
	}
	if onSource >= maxTunnelsPerSource {
		writeError(w, http.StatusConflict, fmt.Sprintf("%s already has %d tunnels: delete one first", s.hostLabel(req.SrcHost), maxTunnelsPerSource))
		return
	}
	if samePort > 0 {
		writeError(w, http.StatusConflict, fmt.Sprintf("port %d on %s is already used by another tunnel", req.SrcPort, s.hostLabel(req.SrcHost)))
		return
	}

	res, err := s.db.Exec(
		`INSERT INTO tunnels (created_by, src_agent_id, src_port, dst_agent_id, dst_port, state, note, expires_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		u.ID, req.SrcHost, req.SrcPort, req.DstHost, req.DstPort, tunnelEnabled, req.Note, expires, time.Now().Unix())
	if err != nil {
		internalError(w, "create tunnel", err)
		return
	}
	id, _ := res.LastInsertId()
	t, _, err := s.loadTunnel(id)
	if err != nil {
		internalError(w, "load tunnel", err)
		return
	}
	// The note is left out of the audit line, like everything a person types in free text.
	s.audit(u.ID, t.SrcID, "tunnel_create", fmt.Sprintf("tunnel=%d %s expires=%s", t.ID, s.tunnelLabel(t), expiresIn))
	s.tunnels.kick()
	writeJSON(w, http.StatusCreated, s.tunnelView(u, t))
}

// PATCH /api/tunnels/{id} {"note": "..."}
func (s *Server) handlePatchTunnel(w http.ResponseWriter, r *http.Request) {
	t, ok := s.requireTunnel(w, r, true)
	if !ok {
		return
	}
	var req struct {
		Note *string `json:"note"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.Note == nil {
		writeError(w, http.StatusBadRequest, "nothing to change: send note")
		return
	}
	note := strings.TrimSpace(*req.Note)
	if !validNote(note) {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("the note may have at most %d characters and no control characters", maxTunnelNote))
		return
	}
	if _, err := s.db.Exec(`UPDATE tunnels SET note = ? WHERE id = ?`, note, t.ID); err != nil {
		internalError(w, "change note", err)
		return
	}
	t.Note = note
	writeJSON(w, http.StatusOK, s.tunnelView(currentUser(r), t))
}

// DELETE /api/tunnels/{id}
func (s *Server) handleDeleteTunnel(w http.ResponseWriter, r *http.Request) {
	t, ok := s.requireTunnel(w, r, true)
	if !ok {
		return
	}
	if _, err := s.db.Exec(`DELETE FROM tunnels WHERE id = ?`, t.ID); err != nil {
		internalError(w, "delete tunnel", err)
		return
	}
	s.audit(currentUser(r).ID, t.SrcID, "tunnel_delete", fmt.Sprintf("tunnel=%d %s", t.ID, s.tunnelLabel(t)))
	s.tunnels.stop(t.ID) // its connections end now, not at the next tick
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/tunnels/{id}/enable brings back a tunnel that was stopped at its host or
// disabled. The person who enables it becomes the one whose right to both hosts is checked
// from then on (D-77: "enabled again by someone allowed"): enabling a tunnel whose creator
// lost the role, as an administrator, would otherwise disable it again at once.
func (s *Server) handleEnableTunnel(w http.ResponseWriter, r *http.Request) {
	t, ok := s.requireTunnel(w, r, true)
	if !ok {
		return
	}
	u := currentUser(r)
	switch {
	case t.State == tunnelEnabled:
		writeError(w, http.StatusConflict, "the tunnel is enabled already")
		return
	case t.State == tunnelDisabled && t.Reason == reasonExpired:
		writeError(w, http.StatusConflict, "the tunnel expired: refresh it with a new lifetime")
		return
	}
	for _, id := range []string{t.SrcID, t.DstID} {
		if !s.requireHostAction(w, u, id, actionShell, "you do not have permission to open a tunnel on this host") {
			return
		}
	}
	res, err := s.db.Exec(`UPDATE tunnels SET state = ?, reason = '', created_by = ? WHERE id = ? AND state != ?`, tunnelEnabled, u.ID, t.ID, tunnelEnabled)
	if err != nil {
		internalError(w, "enable tunnel", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusConflict, "the tunnel is enabled already")
		return
	}
	s.audit(u.ID, t.SrcID, "tunnel_enable", fmt.Sprintf("tunnel=%d %s", t.ID, s.tunnelLabel(t)))
	s.tunnels.kick()
	t, _, err = s.loadTunnel(t.ID)
	if err != nil {
		internalError(w, "load tunnel", err)
		return
	}
	writeJSON(w, http.StatusOK, s.tunnelView(u, t))
}

// POST /api/tunnels/{id}/refresh {"expires_in": "8h"} brings back an expired tunnel with a
// newly chosen lifetime. Unlike /enable (D-84), the caller explicitly picks a new expiry,
// and like /enable, created_by moves to the caller so their shell permission governs it.
func (s *Server) handleRefreshTunnel(w http.ResponseWriter, r *http.Request) {
	t, ok := s.requireTunnel(w, r, true)
	if !ok {
		return
	}
	var req struct {
		ExpiresIn string `json:"expires_in"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	now := time.Now()
	expiresIn, expires, knownExpiry := resolveExpiry(req.ExpiresIn, now)
	if !knownExpiry {
		writeError(w, http.StatusBadRequest, "expires_in must be 1h, 8h, 1d, 7d or never")
		return
	}
	isExpired := (t.State == tunnelDisabled && t.Reason == reasonExpired) || (t.State == tunnelEnabled && t.expired(now))
	if !isExpired {
		writeError(w, http.StatusConflict, "only an expired tunnel can be refreshed")
		return
	}
	u := currentUser(r)
	for _, id := range []string{t.SrcID, t.DstID} {
		if !s.requireHostAction(w, u, id, actionShell, "you do not have permission to open a tunnel on this host") {
			return
		}
	}
	res, err := s.db.Exec(
		`UPDATE tunnels SET state = ?, reason = '', expires_at = ?, created_by = ?
		 WHERE id = ? AND ((state = ? AND reason = ?) OR (state = ? AND expires_at IS NOT NULL AND expires_at <= ?))`,
		tunnelEnabled, expires, u.ID, t.ID, tunnelDisabled, reasonExpired, tunnelEnabled, now.Unix(),
	)
	if err != nil {
		internalError(w, "refresh tunnel", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusConflict, "only an expired tunnel can be refreshed")
		return
	}
	s.audit(u.ID, t.SrcID, "tunnel_refresh", fmt.Sprintf("tunnel=%d %s expires=%s", t.ID, s.tunnelLabel(t), expiresIn))
	s.tunnels.kick()
	t, _, err = s.loadTunnel(t.ID)
	if err != nil {
		internalError(w, "load tunnel", err)
		return
	}
	writeJSON(w, http.StatusOK, s.tunnelView(u, t))
}

// stopTunnelsAtHost is the control message `tunnel_stop` (D-78): the person at the host
// closed every tunnel on it. Every enabled tunnel with that host at either end becomes
// stopped_at_host, and only Enable brings it back.
func (s *Server) stopTunnelsAtHost(agentID string) {
	reason := "stopped at " + s.hostLabel(agentID)
	res, err := s.db.Exec(`UPDATE tunnels SET state = ?, reason = ? WHERE state = ? AND (src_agent_id = ? OR dst_agent_id = ?)`,
		tunnelStoppedAtHost, reason, tunnelEnabled, agentID, agentID)
	if err != nil {
		slog.Error("stop the tunnels of a host", "agent_id", agentID, "err", err)
		return
	}
	n, _ := res.RowsAffected()
	s.audit(0, agentID, "tunnel_stop_host", fmt.Sprintf("tunnels=%d", n)) // nobody logged in: the person at the host
	s.tunnels.kick()
}

// ------------------------------------------------------------------ hnctl forwards

// forwardView is a group of `hnctl forward` connections: one login, one host, one target.
// Headnode does not manage these (the listener is on somebody's computer), so they exist
// here only while they carry a connection.
type forwardView struct {
	LoginID     int64  `json:"login_id"` // the id of the login on the Profile page
	User        string `json:"user"`
	HostID      string `json:"host_id"`
	HostName    string `json:"host_name"`
	Target      string `json:"target"`
	Connections int    `json:"connections"`
}

// hnctlForwards lists the open tunnel sessions of command line logins: the user's own, or
// everybody's for an administrator. hostID, when not empty, keeps one host.
func (s *Server) hnctlForwards(u user, hostID string) ([]forwardView, error) {
	type group struct{ token, host, target string }
	counts := map[group]int{}
	// A session of a stored tunnel has no login (webTokenHash is empty), so it is not one of these.
	open := s.sessions.snapshot(func(sess *session) bool {
		return sess.kind == protocol.KindTunnel && sess.webTokenHash != "" &&
			(u.IsAdmin || sess.userID == u.ID) && (hostID == "" || sess.agentID == hostID)
	})
	for _, sess := range open {
		if target, paired := sess.tunnelInfo(); paired { // not yet joined: not a connection yet
			counts[group{sess.webTokenHash, sess.agentID, target}]++
		}
	}

	list := []forwardView{}
	for g, n := range counts {
		v := forwardView{HostID: g.host, Target: g.target, Connections: n}
		var client string
		err := s.db.QueryRow(
			`SELECT w.rowid, w.client, u.username FROM web_sessions w JOIN users u ON u.id = w.user_id WHERE w.token_hash = ?`,
			g.token).Scan(&v.LoginID, &client, &v.User)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && client != "cli") {
			continue // a browser's screen tunnel, or a login that has just ended
		}
		if err != nil {
			return nil, fmt.Errorf("look up a login: %w", err)
		}
		v.HostName = s.hostLabel(g.host)
		list = append(list, v)
	}
	slices.SortFunc(list, func(a, b forwardView) int {
		return cmp.Or(cmp.Compare(a.User, b.User), cmp.Compare(a.HostName, b.HostName), cmp.Compare(a.Target, b.Target))
	})
	return list, nil
}

// DELETE /api/tunnels/forwards?login=ID&host=ID&target=127.0.0.1:22 ends the open
// connections of one group of `hnctl forward`. hnctl itself keeps listening: it is on a
// computer headnode does not manage, and what stops it is ending that login on the Profile
// page (D-69). The owner of the login and administrators may.
func (s *Server) handleCloseForwards(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	login, err := strconv.ParseInt(r.URL.Query().Get("login"), 10, 64)
	hostID, target := r.URL.Query().Get("host"), r.URL.Query().Get("target")
	if err != nil || hostID == "" || target == "" {
		writeError(w, http.StatusBadRequest, "login, host and target are required")
		return
	}
	var tokenHash string
	var owner int64
	err = s.db.QueryRow(`SELECT token_hash, user_id FROM web_sessions WHERE rowid = ? AND client = 'cli'`, login).Scan(&tokenHash, &owner)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !u.IsAdmin && owner != u.ID) {
		writeError(w, http.StatusNotFound, "forward not found") // someone else's login is "not found", like an unknown one
		return
	}
	if err != nil {
		internalError(w, "look up a login", err)
		return
	}
	ended := s.sessions.endWhere(func(sess *session) bool {
		got, _ := sess.tunnelInfo()
		return sess.kind == protocol.KindTunnel && sess.webTokenHash == tokenHash && sess.agentID == hostID && got == target
	})
	writeJSON(w, http.StatusOK, map[string]int{"ended": ended})
}
