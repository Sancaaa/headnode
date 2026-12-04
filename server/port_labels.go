package server

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Port labels (M18 Part 6, D-103): the name an admin gives a port of a host, like "orchestra-node" for
// 8085. The agent cannot report it (it may not read the processes of other accounts, D-48), and a person
// who deployed the app knows it. A label is kept here, not on the host, and it is sent with the host
// (hosts.go) next to the listeners it describes.

const maxPortLabel = 40

// portLabel is what the page gets, and what PUT answers.
type portLabel struct {
	Proto string `json:"proto"` // "tcp" or "udp"
	Port  int    `json:"port"`
	Label string `json:"label"`
}

// allPortLabels is every host's labels, by host id. The table is small (a handful of names an admin
// typed), so one read serves a whole list of hosts instead of one query per host.
func (s *Server) allPortLabels() (map[string][]portLabel, error) {
	rows, err := s.db.Query(`SELECT agent_id, proto, port, label FROM port_labels ORDER BY agent_id, proto, port`)
	if err != nil {
		return nil, fmt.Errorf("query port labels: %w", err)
	}
	defer rows.Close()
	out := map[string][]portLabel{}
	for rows.Next() {
		var id string
		var l portLabel
		if err := rows.Scan(&id, &l.Proto, &l.Port, &l.Label); err != nil {
			return nil, fmt.Errorf("scan port label: %w", err)
		}
		out[id] = append(out[id], l)
	}
	return out, rows.Err()
}

// portLabelTarget checks the host and the port in the path (admin only is already checked by
// adminOnly in http.go). It answers false after writing the reply. The port is read with Atoi and
// not trusted as written: "08085" and "+8085" are not a port.
func (s *Server) portLabelTarget(w http.ResponseWriter, r *http.Request) (hostID, proto string, port int, ok bool) {
	hostID = r.PathValue("id")
	exists, err := s.hostExists(hostID)
	if err != nil {
		internalError(w, "look up host", err)
		return "", "", 0, false
	}
	if !exists {
		writeError(w, http.StatusNotFound, "host not found")
		return "", "", 0, false
	}
	proto = r.PathValue("proto")
	if proto != "tcp" && proto != "udp" {
		writeError(w, http.StatusBadRequest, "proto must be tcp or udp")
		return "", "", 0, false
	}
	raw := r.PathValue("port")
	port, err = strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 || raw != strconv.Itoa(port) {
		writeError(w, http.StatusBadRequest, "port must be a number from 1 to 65535")
		return "", "", 0, false
	}
	return hostID, proto, port, true
}

// PUT /api/hosts/{id}/port-labels/{proto}/{port}, body {"label": "orchestra-node"}: set or replace the
// label. The answer is the label as stored (trimmed). Writing the same label again changes nothing
// and is not audited again.
func (s *Server) handlePutPortLabel(w http.ResponseWriter, r *http.Request) {
	hostID, proto, port, ok := s.portLabelTarget(w, r)
	if !ok {
		return
	}
	var req struct {
		Label string `json:"label"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	label := strings.TrimSpace(req.Label)
	if !validName(label, maxPortLabel) {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("label must be 1-%d characters, without control characters", maxPortLabel))
		return
	}

	var before string
	err := s.db.QueryRow(`SELECT label FROM port_labels WHERE agent_id = ? AND proto = ? AND port = ?`, hostID, proto, port).Scan(&before)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		internalError(w, "read the port label", err)
		return
	}
	if before != label {
		_, err := s.db.Exec(
			`INSERT INTO port_labels (agent_id, proto, port, label, updated_at, updated_by) VALUES (?, ?, ?, ?, ?, ?)
			 ON CONFLICT (agent_id, proto, port) DO UPDATE SET label = excluded.label, updated_at = excluded.updated_at, updated_by = excluded.updated_by`,
			hostID, proto, port, label, time.Now().Unix(), currentUser(r).ID)
		if err != nil {
			internalError(w, "save the port label", err)
			return
		}
		detail := fmt.Sprintf("port=%s/%d label=%s", proto, port, label)
		if before != "" {
			detail = fmt.Sprintf("port=%s/%d label=%s -> %s", proto, port, before, label)
		}
		s.audit(currentUser(r).ID, hostID, "port_label_set", detail)
	}
	writeJSON(w, http.StatusOK, portLabel{Proto: proto, Port: port, Label: label})
}

// DELETE /api/hosts/{id}/port-labels/{proto}/{port}: remove the label. Removing one that is not there
// is not an error (the page may be showing an old list) and is not audited.
func (s *Server) handleDeletePortLabel(w http.ResponseWriter, r *http.Request) {
	hostID, proto, port, ok := s.portLabelTarget(w, r)
	if !ok {
		return
	}
	var before string
	err := s.db.QueryRow(`DELETE FROM port_labels WHERE agent_id = ? AND proto = ? AND port = ? RETURNING label`, hostID, proto, port).Scan(&before)
	if errors.Is(err, sql.ErrNoRows) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		internalError(w, "delete the port label", err)
		return
	}
	s.audit(currentUser(r).ID, hostID, "port_label_delete", fmt.Sprintf("port=%s/%d label=%s", proto, port, before))
	w.WriteHeader(http.StatusNoContent)
}
