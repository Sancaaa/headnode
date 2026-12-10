package server

import (
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Publish (M19, D-107): an upload becomes reachable without a login at
// /pub/<token>/<name>, so a host that has no agent yet (a fresh VM, cloud-init,
// an Ansible run) can fetch one file with curl. Nothing is public unless
// somebody publishes it on purpose, and a publish can expire or be revoked.

// publishLifetimes are the values of "expires_in" a client may send. "never" is
// also the default when the field is empty.
var publishLifetimes = map[string]time.Duration{
	"15m": 15 * time.Minute,
	"1h":  time.Hour,
	"24h": 24 * time.Hour,
	"7d":  7 * 24 * time.Hour,
}

const (
	maxPublishNote = 100
	// maxListedPublishes is how many publishes the page shows, newest first.
	maxListedPublishes = 500
)

type publishView struct {
	ID            string     `json:"id"`
	FileID        string     `json:"file_id"`
	Name          string     `json:"name"`
	Size          int64      `json:"size"`
	SHA256        string     `json:"sha256"`
	Note          string     `json:"note"`
	Token         string     `json:"token"`
	URL           string     `json:"url"`
	CreatedBy     int64      `json:"created_by"`
	CreatedByName *string    `json:"created_by_name"` // null if that user has been deleted
	CreatedAt     time.Time  `json:"created_at"`
	ExpiresAt     *time.Time `json:"expires_at"` // null = never
	RevokedAt     *time.Time `json:"revoked_at"`
	Downloads     int64      `json:"downloads"`
	Status        string     `json:"status"` // active, expired or revoked
}

// publishSelect is shared by the list and by the lookups of one publish, so a
// publish looks the same wherever it is read. The JOIN with files is on
// purpose: a publish whose upload is gone (it should not happen, see
// handleDeleteFile) is not shown and not served.
const publishSelect = `SELECT p.id, p.file_id, p.name, f.size, f.sha256, p.note, p.token,
	p.created_by, u.username, p.created_at, p.expires_at, p.revoked_at, p.downloads
	FROM published_files p
	JOIN files f ON f.id = p.file_id
	LEFT JOIN users u ON u.id = p.created_by`

func scanPublish(row interface{ Scan(...any) error }, r *http.Request) (publishView, error) {
	var p publishView
	var username sql.NullString
	var created int64
	var expires, revoked sql.NullInt64
	err := row.Scan(&p.ID, &p.FileID, &p.Name, &p.Size, &p.SHA256, &p.Note, &p.Token,
		&p.CreatedBy, &username, &created, &expires, &revoked, &p.Downloads)
	if err != nil {
		return p, err
	}
	p.CreatedAt = time.Unix(created, 0).UTC()
	if username.Valid {
		p.CreatedByName = &username.String
	}
	if expires.Valid {
		t := time.Unix(expires.Int64, 0).UTC()
		p.ExpiresAt = &t
	}
	if revoked.Valid {
		t := time.Unix(revoked.Int64, 0).UTC()
		p.RevokedAt = &t
	}
	switch {
	case p.RevokedAt != nil:
		p.Status = "revoked"
	case p.ExpiresAt != nil && !p.ExpiresAt.After(time.Now()):
		p.Status = "expired"
	default:
		p.Status = "active"
	}
	p.URL = serverURL(r) + "/pub/" + p.Token + "/" + url.PathEscape(p.Name)
	return p, nil
}

// publishAllowed checks the rule every /api/publishes handler starts with: only
// someone who may upload may publish (D-107). It answers the request when not.
func (s *Server) publishAllowed(w http.ResponseWriter, u user) bool {
	allowed, err := s.canUpload(u)
	if err != nil {
		internalError(w, "check permission", err)
		return false
	}
	if !allowed {
		writeError(w, http.StatusForbidden, "you do not have permission to publish files")
		return false
	}
	return true
}

// handleListPublishes is GET /api/publishes: the caller's own publishes, or all
// of them for an admin.
func (s *Server) handleListPublishes(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if !s.publishAllowed(w, u) {
		return
	}
	query := publishSelect
	var args []any
	if !u.IsAdmin {
		query += ` WHERE p.created_by = ?`
		args = append(args, u.ID)
	}
	query += ` ORDER BY p.created_at DESC, p.rowid DESC LIMIT ?`
	args = append(args, maxListedPublishes)

	rows, err := s.db.Query(query, args...)
	if err != nil {
		internalError(w, "list publishes", err)
		return
	}
	defer rows.Close()
	list := []publishView{} // not nil, so "none" is [] and not null
	for rows.Next() {
		p, err := scanPublish(rows, r)
		if err != nil {
			internalError(w, "scan publish", err)
			return
		}
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		internalError(w, "read publishes", err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// handleCreatePublish is POST /api/publishes: make a link for one upload.
func (s *Server) handleCreatePublish(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if s.filesDir == "" {
		writeError(w, http.StatusServiceUnavailable, "file uploads are not set up on this server")
		return
	}
	if !s.publishAllowed(w, u) {
		return
	}
	var req struct {
		FileID    string `json:"file_id"`
		ExpiresIn string `json:"expires_in"`
		Note      string `json:"note"`
	}
	if !readJSON(w, r, &req) {
		return
	}

	expiresIn := req.ExpiresIn
	if expiresIn == "" {
		expiresIn = "never"
	}
	lifetime, timed := publishLifetimes[expiresIn]
	if !timed && expiresIn != "never" {
		writeError(w, http.StatusBadRequest, `expires_in must be "15m", "1h", "24h", "7d" or "never"`)
		return
	}
	note := strings.TrimSpace(req.Note)
	if utf8.RuneCountInString(note) > maxPublishNote || strings.IndexFunc(note, unicode.IsControl) >= 0 || !utf8.ValidString(note) {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("the note can have at most %d characters and no control characters", maxPublishNote))
		return
	}

	// blobMu is the lock that deleting an upload takes (D-38): without it the
	// upload could be deleted between the check below and the insert.
	s.blobMu.Lock()
	defer s.blobMu.Unlock()

	var name, sum string
	var uploadedBy int64
	err := s.db.QueryRow(`SELECT name, sha256, uploaded_by FROM files WHERE id = ?`, req.FileID).Scan(&name, &sum, &uploadedBy)
	// Someone else's upload is "not found", not "forbidden": an operator must not
	// learn which file ids exist.
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !u.IsAdmin && uploadedBy != u.ID) {
		writeError(w, http.StatusNotFound, "file not found")
		return
	}
	if err != nil {
		internalError(w, "look up file", err)
		return
	}

	idSuffix, err := randomHex(8)
	if err != nil {
		internalError(w, "create publish id", err)
		return
	}
	// 32 random bytes: the token is the only thing that protects the file.
	token, err := randomHex(32)
	if err != nil {
		internalError(w, "create publish token", err)
		return
	}
	id := "p_" + idSuffix
	now := time.Now()
	var expires any // NULL = never
	if timed {
		expires = now.Add(lifetime).Unix()
	}
	_, err = s.db.Exec(
		`INSERT INTO published_files (id, file_id, token, name, note, created_by, created_at, expires_at, downloads)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0)`,
		id, req.FileID, token, name, note, u.ID, now.Unix(), expires)
	if err != nil {
		internalError(w, "record publish", err)
		return
	}

	view, err := scanPublish(s.db.QueryRow(publishSelect+` WHERE p.id = ?`, id), r)
	if err != nil {
		internalError(w, "read publish", err)
		return
	}
	// The token is deliberately not in the audit log (D-107): the log is read by
	// administrators who could otherwise fetch every published file.
	s.audit(u.ID, "", "file_publish", fmt.Sprintf("file=%s sha256=%.12s expires=%s", auditText(name), sum, expiresIn))
	slog.Info("file published", "file", name, "expires", expiresIn, "user", u.Username)
	writeJSON(w, http.StatusCreated, view)
}

// ownedPublish loads one publish for a handler that changes it. It answers the
// request (and returns false) when the publish does not exist or belongs to
// someone else: both are 404, so a person cannot probe for other people's ids.
func (s *Server) ownedPublish(w http.ResponseWriter, r *http.Request, u user) (publishView, bool) {
	p, err := scanPublish(s.db.QueryRow(publishSelect+` WHERE p.id = ?`, r.PathValue("id")), r)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !u.IsAdmin && p.CreatedBy != u.ID) {
		writeError(w, http.StatusNotFound, "publish not found")
		return p, false
	}
	if err != nil {
		internalError(w, "look up publish", err)
		return p, false
	}
	return p, true
}

// handleRevokePublish is POST /api/publishes/{id}/revoke.
func (s *Server) handleRevokePublish(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if !s.publishAllowed(w, u) {
		return
	}
	p, ok := s.ownedPublish(w, r, u)
	if !ok {
		return
	}
	// "AND revoked_at IS NULL" makes two simultaneous revokes safe: only one wins.
	res, err := s.db.Exec(`UPDATE published_files SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, time.Now().Unix(), p.ID)
	if err != nil {
		internalError(w, "revoke publish", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusConflict, "this link is already revoked")
		return
	}
	updated, err := scanPublish(s.db.QueryRow(publishSelect+` WHERE p.id = ?`, p.ID), r)
	if err != nil {
		internalError(w, "read publish", err)
		return
	}
	s.audit(u.ID, "", "file_unpublish", fmt.Sprintf("file=%s sha256=%.12s", auditText(p.Name), p.SHA256))
	slog.Info("file unpublished", "file", p.Name, "user", u.Username)
	writeJSON(w, http.StatusOK, updated)
}

// handleDeletePublish is DELETE /api/publishes/{id}: remove the record of a link
// that no longer works. An active link must be revoked first, so that taking a
// file offline is always an explicit, audited step.
func (s *Server) handleDeletePublish(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if !s.publishAllowed(w, u) {
		return
	}
	p, ok := s.ownedPublish(w, r, u)
	if !ok {
		return
	}
	if p.Status == "active" {
		writeError(w, http.StatusConflict, "this link is still active: revoke it first")
		return
	}
	if _, err := s.db.Exec(`DELETE FROM published_files WHERE id = ?`, p.ID); err != nil {
		internalError(w, "delete publish", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// activePublishedFiles is the set of upload ids that have a link which works
// right now. Such an upload cannot be deleted (D-107), and the Uploads page
// shows it as in use.
func (s *Server) activePublishedFiles() (map[string]bool, error) {
	rows, err := s.db.Query(
		`SELECT DISTINCT file_id FROM published_files
		 WHERE revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?)`, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	set := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		set[id] = true
	}
	return set, rows.Err()
}

// isHexToken tells whether s could be a token we made: 64 lowercase hex
// characters. Anything else cannot match, so there is no need to ask the database.
func isHexToken(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// handlePublicFile is GET /pub/{token} and GET /pub/{token}/{name}. It is on
// the outer mux, so no login is needed: the token is the credential. {name} is
// only there so the URL ends with the file name (curl -O, readable scripts).
//
// Unknown, revoked and expired tokens all answer the same 404, so the answer
// does not tell a guesser anything. Failed lookups count against the client's
// address (pubLimit), which makes guessing a 256-bit token even more hopeless.
func (s *Server) handlePublicFile(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if wait := s.pubLimit.wait(ip); wait > 0 {
		seconds := int((wait + time.Second - 1) / time.Second) // round up
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		writeError(w, http.StatusTooManyRequests, fmt.Sprintf("too many failed attempts, try again in %d seconds", seconds))
		return
	}
	notFound := func() {
		s.pubLimit.fail(ip)
		writeError(w, http.StatusNotFound, "file not found")
	}
	if s.filesDir == "" {
		notFound()
		return
	}
	token := r.PathValue("token")
	if !isHexToken(token) {
		notFound()
		return
	}

	var name, sum string
	err := s.db.QueryRow(
		`SELECT p.name, f.sha256 FROM published_files p JOIN files f ON f.id = p.file_id
		 WHERE p.token = ? AND p.revoked_at IS NULL AND (p.expires_at IS NULL OR p.expires_at > ?)`,
		token, time.Now().Unix()).Scan(&name, &sum)
	if errors.Is(err, sql.ErrNoRows) {
		notFound()
		return
	}
	if err != nil {
		internalError(w, "look up publish", err)
		return
	}
	// A HEAD request (a script checking the size) does not count as a download.
	// The conditions are repeated so a revoke that landed since the lookup wins.
	if r.Method != http.MethodHead {
		res, err := s.db.Exec(
			`UPDATE published_files SET downloads = downloads + 1
			 WHERE token = ? AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?)`,
			token, time.Now().Unix())
		if err != nil {
			internalError(w, "count download", err)
			return
		}
		if n, _ := res.RowsAffected(); n == 0 {
			notFound()
			return
		}
	}
	file, err := os.Open(filepath.Join(s.filesDir, sum))
	if err != nil {
		internalError(w, "open published file", err)
		return
	}
	defer file.Close()

	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	// FormatMediaType quotes the name and encodes non-ASCII characters.
	if disposition := mime.FormatMediaType("attachment", map[string]string{"filename": name}); disposition != "" {
		h.Set("Content-Disposition", disposition)
	}
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	http.ServeContent(w, r, name, time.Time{}, file)
}
