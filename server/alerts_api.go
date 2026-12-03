package server

import (
	"fmt"
	"net/http"
	"time"
)

// The routes of alerts (protocol.md §1, D-80). A user sees and acks the alerts of the hosts
// they may see, and never learns that the others exist (D-24): the same 404 as for an alert
// that is not there.

// alertView is an alert as the page shows it.
type alertView struct {
	ID         int64      `json:"id"`
	Rule       string     `json:"rule"` // host_offline, disk_full, memory_full, tunnel_down, service_down or agent_outdated
	Severity   string     `json:"severity"`
	Host       string     `json:"host"` // the agent id
	HostName   string     `json:"host_name"`
	Subject    string     `json:"subject"` // a tunnel's id for tunnel_down, a unit for service_down, else ""
	Detail     string     `json:"detail"`  // the value that caused it, in words
	OpenedAt   time.Time  `json:"opened_at"`
	ResolvedAt *time.Time `json:"resolved_at"` // null while it is open
	AckedBy    string     `json:"acked_by"`    // the username, "" when nobody did
	AckedAt    *time.Time `json:"acked_at"`
	// When the mute of its host ends, null when the host is not muted: the page shows the
	// alert muted, like an acked one.
	MutedUntil *time.Time `json:"muted_until"`
}

// alertAction is what a person must be allowed on the host to know about an alert: seeing it, for
// all but one rule. The name of a watched service says what runs on the host, which a viewer is
// not told anywhere else (the listening ports of D-77, the states of D-82), so that alert needs
// the role of a shell. It is the one rule for the list, the ack and the Telegram message.
func alertAction(rule string) action {
	if rule == ruleServiceDown {
		return actionShell
	}
	return actionView
}

func (s *Server) alertView(a alertRow, mutes map[string]time.Time) alertView {
	v := alertView{
		ID: a.ID, Rule: a.Rule, Severity: a.Severity, Host: a.AgentID, HostName: s.hostLabel(a.AgentID),
		Subject: a.Subject, Detail: a.Detail, OpenedAt: time.Unix(a.OpenedAt, 0).UTC(),
	}
	if a.ResolvedAt.Valid {
		at := time.Unix(a.ResolvedAt.Int64, 0).UTC()
		v.ResolvedAt = &at
	}
	if a.AckedAt.Valid {
		at := time.Unix(a.AckedAt.Int64, 0).UTC()
		v.AckedAt = &at
		if err := s.db.QueryRow(`SELECT username FROM users WHERE id = ?`, a.AckedBy.Int64).Scan(&v.AckedBy); err != nil {
			v.AckedBy = "(deleted user)"
		}
	}
	if until, ok := mutes[a.AgentID]; ok {
		at := until.UTC()
		v.MutedUntil = &at
	}
	return v
}

// GET /api/alerts[?all=1]: the open alerts, and with all=1 the ones resolved in the last 7 days
// too. Open ones first, then the newest.
func (s *Server) handleListAlerts(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	now := time.Now()

	tail := `WHERE resolved_at IS NULL ORDER BY opened_at DESC, id DESC`
	var args []any
	if r.URL.Query().Get("all") == "1" {
		tail = `WHERE resolved_at IS NULL OR resolved_at >= ? ORDER BY resolved_at IS NOT NULL, opened_at DESC, id DESC`
		args = []any{now.Add(-alertKeep).Unix()}
	}
	rows, err := s.loadAlerts(tail, args...)
	if err != nil {
		internalError(w, "list alerts", err)
		return
	}
	mutes, err := s.activeMutes(now)
	if err != nil {
		internalError(w, "read mutes", err)
		return
	}
	views := []alertView{} // not nil, so an empty list is [] and not null
	for _, a := range rows {
		visible, err := s.can(u, a.AgentID, alertAction(a.Rule))
		if err != nil {
			internalError(w, "check permission", err)
			return
		}
		if visible {
			views = append(views, s.alertView(a, mutes))
		}
	}
	writeJSON(w, http.StatusOK, views)
}

// POST /api/alerts/{id}/ack: the alert stays open until it resolves, but is not sent again.
// Anyone who may see the host may do it; doing it twice is not an error.
func (s *Server) handleAckAlert(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusNotFound, "alert not found")
		return
	}
	a, found, err := s.loadAlert(id)
	if err != nil {
		internalError(w, "load alert", err)
		return
	}
	visible := false
	if found {
		if visible, err = s.can(u, a.AgentID, alertAction(a.Rule)); err != nil {
			internalError(w, "check permission", err)
			return
		}
	}
	if !found || !visible {
		writeError(w, http.StatusNotFound, "alert not found")
		return
	}
	if a.ResolvedAt.Valid {
		writeError(w, http.StatusConflict, "this alert is resolved already")
		return
	}

	// "AND acked_at IS NULL": the first person to ack is the one on record.
	res, err := s.db.Exec(`UPDATE alerts SET acked_by = ?, acked_at = ? WHERE id = ? AND acked_at IS NULL`, u.ID, time.Now().Unix(), id)
	if err != nil {
		internalError(w, "ack alert", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 1 {
		s.audit(u.ID, a.AgentID, "alert_ack", fmt.Sprintf("alert=%d rule=%s subject=%s", a.ID, a.Rule, a.Subject))
	}
	if a, _, err = s.loadAlert(id); err != nil {
		internalError(w, "load alert", err)
		return
	}
	mutes, err := s.activeMutes(time.Now())
	if err != nil {
		internalError(w, "read mutes", err)
		return
	}
	writeJSON(w, http.StatusOK, s.alertView(a, mutes))
}

// muteChoices are the lengths the page offers, in hours.
var muteChoices = map[int]bool{1: true, 8: true, 24: true}

const mutePermission = "only an operator of this host, or an administrator, may mute it"

// PUT /api/hosts/{id}/mute {"hours": 1 | 8 | 24}: nothing about the host is sent until then,
// for maintenance. Alerts are still recorded. The length is asked for and not an end time,
// so that the server's clock decides and a browser with the wrong date cannot mute for a week.
func (s *Server) handleMuteHost(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	hostID := r.PathValue("id")
	if !s.requireHostAction(w, u, hostID, actionShell, mutePermission) {
		return
	}
	var req struct {
		Hours int `json:"hours"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if !muteChoices[req.Hours] {
		writeError(w, http.StatusBadRequest, "hours must be 1, 8 or 24")
		return
	}
	until := time.Now().Add(time.Duration(req.Hours) * time.Hour)
	if _, err := s.db.Exec(
		`INSERT INTO host_mutes (agent_id, until, muted_by) VALUES (?, ?, ?)
		 ON CONFLICT(agent_id) DO UPDATE SET until = excluded.until, muted_by = excluded.muted_by`,
		hostID, until.Unix(), u.ID); err != nil {
		internalError(w, "mute host", err)
		return
	}
	s.audit(u.ID, hostID, "host_mute", fmt.Sprintf("for=%dh", req.Hours))
	writeJSON(w, http.StatusOK, map[string]any{"muted_until": until.UTC()})
}

// DELETE /api/hosts/{id}/mute → 204. Unmuting a host that is not muted is not an error.
func (s *Server) handleUnmuteHost(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	hostID := r.PathValue("id")
	if !s.requireHostAction(w, u, hostID, actionShell, mutePermission) {
		return
	}
	res, err := s.db.Exec(`DELETE FROM host_mutes WHERE agent_id = ?`, hostID)
	if err != nil {
		internalError(w, "unmute host", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 1 {
		s.audit(u.ID, hostID, "host_unmute", "")
	}
	w.WriteHeader(http.StatusNoContent)
}

// GET /api/settings/alerts (administrators)
func (s *Server) handleGetAlertSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.loadAlertSettings())
}

// PUT /api/settings/alerts (administrators): every field, so that a missing one is an error
// and not a quiet 0.
func (s *Server) handlePutAlertSettings(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var req alertSettings
	if !readJSON(w, r, &req) {
		return
	}
	if msg := req.check(); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if err := s.saveAlertSettings(req); err != nil {
		internalError(w, "save alert settings", err)
		return
	}
	s.audit(u.ID, "", "alert_settings", fmt.Sprintf("offline=%dm disk=%d%% memory=%d%%/%dm tunnel=%dm",
		req.OfflineMinutes, req.DiskPercent, req.MemoryPercent, req.MemoryMinutes, req.TunnelMinutes))
	writeJSON(w, http.StatusOK, req)
}
