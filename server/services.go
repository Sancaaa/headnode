package server

import (
	"errors"
	"log/slog"
	"net/http"
	"slices"

	"headnode/protocol"
)

// The Services tab's server side (M16, D-82, D-91): the units a host's owner wants watched. The
// tab itself is a session the agent serves (sessions.go); what lives here is the list, which is
// kept on the server so that it survives an agent restart, and is told to the agent.

// cleanServiceControl keeps the names of a hello's service_control that are the name of one
// service, once each and at most as many as a host may watch (M17, D-93). It is nil for a host
// that did not say it runs systemd: such a host has no tab, so nothing is offered for it. The
// agent applies a stricter rule of its own; this is what the server will pass on to a page.
func cleanServiceControl(names []string, services bool) []string {
	if !services {
		return nil
	}
	var out []string
	for _, name := range names {
		if !protocol.ValidServiceName(name) || slices.Contains(out, name) {
			continue
		}
		if out = append(out, name); len(out) == protocol.MaxWatched {
			break
		}
	}
	return out
}

// watchedUnits is the host's watched units, sorted. It is [] and not nil, so JSON says [].
func (s *Server) watchedUnits(hostID string) ([]string, error) {
	rows, err := s.db.Query(`SELECT unit FROM watched_services WHERE agent_id = ? ORDER BY unit`, hostID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	units := []string{}
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		units = append(units, u)
	}
	return units, rows.Err()
}

// allWatched is every host's watched units, for the alert engine's look at all of them.
func (s *Server) allWatched() (map[string][]string, error) {
	rows, err := s.db.Query(`SELECT agent_id, unit FROM watched_services ORDER BY agent_id, unit`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var id, unit string
		if err := rows.Scan(&id, &unit); err != nil {
			return nil, err
		}
		out[id] = append(out[id], unit)
	}
	return out, rows.Err()
}

// sendWatchSet tells the host's agent the whole list. It does nothing for a host that is offline
// or cannot watch (no systemd, an agent older than 0.15.0): the list is sent again at the next
// connection, and a failure here is only logged, because the list in the database is the truth
// and the agent hears it again.
func (s *Server) sendWatchSet(hostID string) {
	if !s.agents.servicesCapable(hostID) {
		return
	}
	units, err := s.watchedUnits(hostID)
	if err != nil {
		slog.Error("read the watched services", "agent_id", hostID, "err", err)
		return
	}
	if err := s.agents.send(hostID, protocol.TypeWatchSet, protocol.WatchSet{Units: units}); err != nil && !errors.Is(err, errAgentOffline) {
		slog.Warn("tell the agent which services to watch", "agent_id", hostID, "err", err)
	}
}

// watchedHost checks that the user may use the Services of this host: they see it (404 if not,
// D-24) and have the role of a shell on it (403), the same as for opening the tab. It answers
// false after writing the reply.
func (s *Server) watchedHost(w http.ResponseWriter, r *http.Request) (hostID string, ok bool) {
	u := currentUser(r)
	hostID = r.PathValue("id")
	_, exists, err := s.hostOS(hostID)
	if err != nil {
		internalError(w, "look up host", err)
		return "", false
	}
	canView, err := s.can(u, hostID, actionView)
	if err != nil {
		internalError(w, "check permission", err)
		return "", false
	}
	if !exists || !canView {
		writeError(w, http.StatusNotFound, "host not found")
		return "", false
	}
	canShell, err := s.can(u, hostID, actionShell)
	if err != nil {
		internalError(w, "check permission", err)
		return "", false
	}
	if !canShell {
		writeError(w, http.StatusForbidden, "you do not have permission to see the services of this host")
		return "", false
	}
	return hostID, true
}

func (s *Server) writeWatched(w http.ResponseWriter, hostID string) {
	units, err := s.watchedUnits(hostID)
	if err != nil {
		internalError(w, "read the watched services", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"units": units})
}

// GET /api/hosts/{id}/watched → {"units": ["caddy", …]}
func (s *Server) handleGetWatched(w http.ResponseWriter, r *http.Request) {
	hostID, ok := s.watchedHost(w, r)
	if !ok {
		return
	}
	s.writeWatched(w, hostID)
}

// PUT /api/hosts/{id}/watched/{unit}: pin a service. Pinning one that is pinned already is not
// an error and is not audited again. The answer is the whole list.
func (s *Server) handlePutWatched(w http.ResponseWriter, r *http.Request) {
	hostID, ok := s.watchedHost(w, r)
	if !ok {
		return
	}
	unit := r.PathValue("unit")
	if !protocol.ValidServiceName(unit) {
		writeError(w, http.StatusBadRequest, "unit must be the name of one service, without the .service ending")
		return
	}
	units, err := s.watchedUnits(hostID)
	if err != nil {
		internalError(w, "read the watched services", err)
		return
	}
	already := false
	for _, have := range units {
		already = already || have == unit
	}
	if !already && len(units) >= protocol.MaxWatched {
		writeError(w, http.StatusConflict, "a host may watch at most 50 services: unpin one first")
		return
	}
	if !already {
		if _, err := s.db.Exec(`INSERT INTO watched_services (agent_id, unit) VALUES (?, ?)`, hostID, unit); err != nil {
			internalError(w, "watch the service", err)
			return
		}
		s.audit(currentUser(r).ID, hostID, "service_watch", "unit="+unit)
		s.sendWatchSet(hostID)
	}
	s.writeWatched(w, hostID)
}

// DELETE /api/hosts/{id}/watched/{unit}: unpin it. Its open alert resolves at the next look,
// because the unit is no longer wanted.
func (s *Server) handleDeleteWatched(w http.ResponseWriter, r *http.Request) {
	hostID, ok := s.watchedHost(w, r)
	if !ok {
		return
	}
	unit := r.PathValue("unit")
	res, err := s.db.Exec(`DELETE FROM watched_services WHERE agent_id = ? AND unit = ?`, hostID, unit)
	if err != nil {
		internalError(w, "stop watching the service", err)
		return
	}
	if n, _ := res.RowsAffected(); n > 0 {
		s.audit(currentUser(r).ID, hostID, "service_unwatch", "unit="+unit)
		s.sendWatchSet(hostID)
	}
	s.writeWatched(w, hostID)
}
