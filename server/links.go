package server

import (
	"net/http"
	"net/url"
	"strings"
)

// Links to the other dashboards (M15, D-81, D-90, D-95): one address each for infra-node,
// orchestra-node and factory-node, the same for everybody, set by an admin in Settings. The
// server only stores them and hands them to the page in /api/me; it never calls them.

const (
	maxLinkLen              = 2048
	settingsInfraURLKey     = "infra_url"
	settingsOrchestraURLKey = "orchestra_url"
	settingsFactoryURLKey   = "factory_url"
)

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

// dashboardLinks reads the three addresses. A missing row is "", so a new database has no links.
func (s *Server) dashboardLinks() (infra, orchestra, factory string, err error) {
	rows, err := s.db.Query(`SELECT key, value FROM settings WHERE key IN (?, ?, ?)`, settingsInfraURLKey, settingsOrchestraURLKey, settingsFactoryURLKey)
	if err != nil {
		return "", "", "", err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return "", "", "", err
		}
		switch k {
		case settingsInfraURLKey:
			infra = v
		case settingsOrchestraURLKey:
			orchestra = v
		case settingsFactoryURLKey:
			factory = v
		}
	}
	return infra, orchestra, factory, rows.Err()
}

// PUT /api/settings/links {"infra_url": "https://…", "orchestra_url": "", "factory_url": ""} → all three
// as saved (admin only). All three fields are required, so a form that sends fewer cannot erase
// the others by mistake; an empty text hides that link.
func (s *Server) handlePutLinkSettings(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var req struct {
		InfraURL     *string `json:"infra_url"`
		OrchestraURL *string `json:"orchestra_url"`
		FactoryURL   *string `json:"factory_url"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.InfraURL == nil || req.OrchestraURL == nil || req.FactoryURL == nil {
		writeError(w, http.StatusBadRequest, "infra_url, orchestra_url and factory_url are all required (an empty text hides the link)")
		return
	}
	infra, ok1 := cleanDashboardURL(*req.InfraURL)
	orchestra, ok2 := cleanDashboardURL(*req.OrchestraURL)
	factory, ok3 := cleanDashboardURL(*req.FactoryURL)
	if !ok1 || !ok2 || !ok3 {
		writeError(w, http.StatusBadRequest, "an address must start with https:// and have a host, nothing after it, at most 2048 characters")
		return
	}
	// One transaction, so a failure cannot leave some addresses new and the others old.
	tx, err := s.db.Begin()
	if err != nil {
		internalError(w, "save the links", err)
		return
	}
	defer tx.Rollback()
	for _, kv := range [][2]string{{settingsInfraURLKey, infra}, {settingsOrchestraURLKey, orchestra}, {settingsFactoryURLKey, factory}} {
		if kv[1] == "" {
			_, err = tx.Exec(`DELETE FROM settings WHERE key = ?`, kv[0])
		} else {
			_, err = tx.Exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, kv[0], kv[1])
		}
		if err != nil {
			internalError(w, "save the links", err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		internalError(w, "save the links", err)
		return
	}
	s.audit(u.ID, "", "dashboard_links", "infra="+infra+" orchestra="+orchestra+" factory="+factory)
	writeJSON(w, http.StatusOK, map[string]string{"infra_url": infra, "orchestra_url": orchestra, "factory_url": factory})
}
