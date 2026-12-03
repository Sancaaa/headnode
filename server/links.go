package server

import (
	"net/http"
	"net/url"
	"strings"
)

// Links to the other dashboards (M15, D-81, D-89): each person keeps the addresses of their own
// infra-node and orchestra-node on the Profile, and the page shows them as links. The server
// only stores them; it never calls them.

const maxLinkLen = 2048

// cleanDashboardURL checks an address that the page will put in an href. Only https: a
// `javascript:` address there would run in headnode's own page. "" is allowed and means none.
// The closing slash is dropped so that the page can add its own path.
func cleanDashboardURL(raw string) (string, bool) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" {
		return "", true
	}
	if len(raw) > maxLinkLen {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(raw, " \t\r\n") {
		return "", false
	}
	return raw, true
}

// ownLinks reads the two addresses of one user.
func (s *Server) ownLinks(userID int64) (infra, orchestra string, err error) {
	err = s.db.QueryRow(`SELECT infra_url, orchestra_url FROM users WHERE id = ?`, userID).Scan(&infra, &orchestra)
	return infra, orchestra, err
}

// PUT /api/me/links {"infra_url": "https://…", "orchestra_url": ""} → both as saved. Both
// fields are required, so a form that sends only one cannot erase the other by mistake; an
// empty text hides that link.
func (s *Server) handlePutMyLinks(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var req struct {
		InfraURL     *string `json:"infra_url"`
		OrchestraURL *string `json:"orchestra_url"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.InfraURL == nil || req.OrchestraURL == nil {
		writeError(w, http.StatusBadRequest, "infra_url and orchestra_url are both required (an empty text hides the link)")
		return
	}
	infra, ok1 := cleanDashboardURL(*req.InfraURL)
	orchestra, ok2 := cleanDashboardURL(*req.OrchestraURL)
	if !ok1 || !ok2 {
		writeError(w, http.StatusBadRequest, "an address must start with https:// and have a host, nothing after it, at most 2048 characters")
		return
	}
	if _, err := s.db.Exec(`UPDATE users SET infra_url = ?, orchestra_url = ? WHERE id = ?`, infra, orchestra, u.ID); err != nil {
		internalError(w, "save the links", err)
		return
	}
	s.audit(u.ID, "", "profile_links", "infra="+infra+" orchestra="+orchestra)
	writeJSON(w, http.StatusOK, map[string]string{"infra_url": infra, "orchestra_url": orchestra})
}
