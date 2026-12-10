package server

import (
	"net/http"
	"strings"
	"testing"
)

// Tests for the port labels (M18 Part 6, D-103): who may change one, what is refused, what is audited,
// who is sent them, and that they go with the host.

func portLabelPath(w *permWorld, host, proto, port string) string {
	return "/api/hosts/" + w.hosts[host] + "/port-labels/" + proto + "/" + port
}

func putPortLabel(t *testing.T, w *permWorld, who, host, proto, port, label string) int {
	t.Helper()
	return sendJSON(t, w.clients[who], w.srv, "PUT", portLabelPath(w, host, proto, port), map[string]string{"label": label}, nil)
}

// portLabelsOf is what a person is sent for the host: the labels in its JSON.
func portLabelsOf(t *testing.T, w *permWorld, who, hostName string) []portLabel {
	t.Helper()
	var h host
	if code := getJSON(t, w.clients[who], w.srv, "/api/hosts/"+w.hosts[hostName], &h); code != http.StatusOK {
		t.Fatalf("%s reading %s: status = %d", who, hostName, code)
	}
	return h.PortLabels
}

func portLabelRows(t *testing.T, w *permWorld) []auditRow {
	t.Helper()
	var out []auditRow
	for _, r := range auditRows(t, w.s.db) {
		if strings.HasPrefix(r.Action, "port_label_") {
			out = append(out, r)
		}
	}
	return out
}

// Only an administrator names a port: everybody who can open the host reads the name, so it is the
// same kind of change as renaming the host. An operator may open a shell and still may not.
func TestPortLabelsAreAdminOnly(t *testing.T) {
	w := newPermWorld(t)
	for _, who := range []string{"alice", "bob", "carol"} { // an operator, a viewer, nobody
		if code := putPortLabel(t, w, who, "web-01", "tcp", "8085", "orchestra-node"); code != http.StatusForbidden {
			t.Errorf("%s PUT: status = %d, want 403", who, code)
		}
		if code := sendJSON(t, w.clients[who], w.srv, "DELETE", portLabelPath(w, "web-01", "tcp", "8085"), nil, nil); code != http.StatusForbidden {
			t.Errorf("%s DELETE: status = %d, want 403", who, code)
		}
	}
	if n := count(t, w.s.db, `SELECT COUNT(*) FROM port_labels`); n != 0 {
		t.Errorf("%d labels stored after only refused requests, want 0", n)
	}
	if rows := portLabelRows(t, w); len(rows) != 0 {
		t.Errorf("audit rows after only refused requests: %+v", rows)
	}

	var got portLabel
	if code := sendJSON(t, w.clients["root"], w.srv, "PUT", portLabelPath(w, "web-01", "tcp", "8085"), map[string]string{"label": "orchestra-node"}, &got); code != http.StatusOK {
		t.Fatalf("admin PUT: status = %d, want 200", code)
	}
	if got != (portLabel{Proto: "tcp", Port: 8085, Label: "orchestra-node"}) {
		t.Errorf("answer = %+v", got)
	}
}

func TestPortLabelIsValidated(t *testing.T) {
	w := newPermWorld(t)
	put := func(proto, port, label string) int { return putPortLabel(t, w, "root", "web-01", proto, port, label) }

	for _, c := range []struct{ name, proto, port, label string }{
		{"proto", "icmp", "80", "x"},
		{"proto in capitals", "TCP", "80", "x"},
		{"port zero", "tcp", "0", "x"},
		{"port too big", "tcp", "65536", "x"},
		{"port negative", "tcp", "-1", "x"},
		{"port not a number", "tcp", "http", "x"},
		{"port with a leading zero", "tcp", "08085", "x"},
		{"port with a plus", "tcp", "+80", "x"},
		{"label empty", "tcp", "80", ""},
		{"label blank", "tcp", "80", "   \t"},
		{"label too long", "tcp", "80", strings.Repeat("a", 41)},
		{"label with a control character", "tcp", "80", "a\nb"},
	} {
		if code := put(c.proto, c.port, c.label); code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", c.name, code)
		}
	}
	if code := sendJSON(t, w.clients["root"], w.srv, "PUT", portLabelPath(w, "web-01", "tcp", "80"), "not an object", nil); code != http.StatusBadRequest {
		t.Errorf("a body that is not an object: status = %d, want 400", code)
	}
	// A host that does not exist is a 404, for PUT and for DELETE.
	if code := sendJSON(t, w.clients["root"], w.srv, "PUT", "/api/hosts/a_nope/port-labels/tcp/80", map[string]string{"label": "x"}, nil); code != http.StatusNotFound {
		t.Errorf("unknown host PUT: status = %d, want 404", code)
	}
	if code := sendJSON(t, w.clients["root"], w.srv, "DELETE", "/api/hosts/a_nope/port-labels/tcp/80", nil, nil); code != http.StatusNotFound {
		t.Errorf("unknown host DELETE: status = %d, want 404", code)
	}
	if n := count(t, w.s.db, `SELECT COUNT(*) FROM port_labels`); n != 0 {
		t.Errorf("%d labels stored after only refused requests, want 0", n)
	}

	// The limits themselves are allowed: 40 characters (counted as characters, not bytes), 1 and 65535,
	// and the spaces around a label are not part of it.
	if code := put("tcp", "1", strings.Repeat("é", 40)); code != http.StatusOK {
		t.Errorf("40 characters: status = %d, want 200", code)
	}
	if code := put("udp", "65535", "x"); code != http.StatusOK {
		t.Errorf("port 65535: status = %d, want 200", code)
	}
	var got portLabel
	if code := sendJSON(t, w.clients["root"], w.srv, "PUT", portLabelPath(w, "web-01", "tcp", "80"), map[string]string{"label": "  caddy \n"}, &got); code != http.StatusOK || got.Label != "caddy" {
		t.Errorf("a label with spaces around it: status = %d, label = %q, want 200 and \"caddy\"", code, got.Label)
	}
}

// Setting, replacing and removing a label are each one audit line; doing nothing is none. The same port
// on tcp and on udp are two labels.
func TestPortLabelChangesAreAudited(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]

	putPortLabel(t, w, "root", "web-01", "tcp", "8085", "orchestra")
	putPortLabel(t, w, "root", "web-01", "tcp", "8085", "orchestra") // the same again: nothing changed
	putPortLabel(t, w, "root", "web-01", "tcp", "8085", "orchestra-node")
	putPortLabel(t, w, "root", "web-01", "udp", "8085", "other")
	if code := sendJSON(t, w.clients["root"], w.srv, "DELETE", portLabelPath(w, "web-01", "udp", "8085"), nil, nil); code != http.StatusNoContent {
		t.Errorf("DELETE: status = %d, want 204", code)
	}
	// Removing what is not there is not an error and not a change.
	if code := sendJSON(t, w.clients["root"], w.srv, "DELETE", portLabelPath(w, "web-01", "udp", "8085"), nil, nil); code != http.StatusNoContent {
		t.Errorf("DELETE again: status = %d, want 204", code)
	}

	rows := portLabelRows(t, w)
	want := []struct{ action, detail string }{
		{"port_label_set", "port=tcp/8085 label=orchestra"},
		{"port_label_set", "port=tcp/8085 label=orchestra -> orchestra-node"},
		{"port_label_set", "port=udp/8085 label=other"},
		{"port_label_delete", "port=udp/8085 label=other"},
	}
	if len(rows) != len(want) {
		t.Fatalf("audit rows = %+v, want %d of them", rows, len(want))
	}
	for i, wnt := range want {
		if rows[i].Action != wnt.action || rows[i].Detail != wnt.detail {
			t.Errorf("audit row %d = %s %q, want %s %q", i, rows[i].Action, rows[i].Detail, wnt.action, wnt.detail)
		}
		if !rows[i].UserID.Valid || !rows[i].AgentID.Valid || rows[i].AgentID.String != web {
			t.Errorf("audit row %d: user %v, host %v, want the admin and %s", i, rows[i].UserID, rows[i].AgentID, web)
		}
	}
	if got := portLabelsOf(t, w, "root", "web-01"); len(got) != 1 || got[0].Label != "orchestra-node" {
		t.Errorf("labels after all this = %+v, want only tcp 8085 orchestra-node", got)
	}
}

// A label is for the people who see the host's ports, whether or not the port is open now (every host
// in a test world is offline), and it belongs to its host only. Deleting the host deletes its labels.
func TestPortLabelsAreSentWithTheHost(t *testing.T) {
	w := newPermWorld(t)
	putPortLabel(t, w, "root", "web-01", "tcp", "8085", "orchestra-node")
	putPortLabel(t, w, "root", "web-01", "tcp", "22", "ssh")
	putPortLabel(t, w, "root", "lab-01", "tcp", "8085", "something else")

	got := portLabelsOf(t, w, "alice", "web-01") // an operator may open a shell: they see the ports
	if len(got) != 2 || got[0] != (portLabel{"tcp", 22, "ssh"}) || got[1] != (portLabel{"tcp", 8085, "orchestra-node"}) {
		t.Errorf("operator sees %+v, want tcp 22 and tcp 8085 of this host, in order", got)
	}
	if got := portLabelsOf(t, w, "bob", "web-01"); len(got) != 0 { // a viewer is not told what runs there
		t.Errorf("viewer sees %+v, want none", got)
	}
	var list []host
	if code := getJSON(t, w.clients["root"], w.srv, "/api/hosts", &list); code != http.StatusOK {
		t.Fatalf("list: status = %d", code)
	}
	for _, h := range list {
		want := map[string]int{w.hosts["web-01"]: 2, w.hosts["lab-01"]: 1, w.hosts["orphan"]: 0}[h.ID]
		if len(h.PortLabels) != want {
			t.Errorf("host %s in the list has %d labels, want %d", h.Name, len(h.PortLabels), want)
		}
	}

	if code := sendJSON(t, w.clients["root"], w.srv, "DELETE", "/api/hosts/"+w.hosts["web-01"], nil, nil); code != http.StatusNoContent {
		t.Fatalf("delete host: status = %d", code)
	}
	if n := count(t, w.s.db, `SELECT COUNT(*) FROM port_labels WHERE agent_id = ?`, w.hosts["web-01"]); n != 0 {
		t.Errorf("%d labels left after the host was deleted, want 0", n)
	}
	if n := count(t, w.s.db, `SELECT COUNT(*) FROM port_labels`); n != 1 {
		t.Errorf("%d labels in all after that, want the one of the other host", n)
	}
}

// The database refuses what the handler would have refused, as a second line (migrations.go).
func TestPortLabelsTableRefusesBadRows(t *testing.T) {
	db := openTestDB(t)
	host := addHost(t, db, "h", 0)
	insert := func(proto string, port int, label string) error {
		_, err := db.Exec(`INSERT INTO port_labels (agent_id, proto, port, label, updated_at) VALUES (?, ?, ?, ?, 1)`, host, proto, port, label)
		return err
	}
	if err := insert("tcp", 80, "ok"); err != nil {
		t.Fatalf("a good row: %v", err)
	}
	for _, c := range []struct {
		name string
		err  error
	}{
		{"the same port twice", insert("tcp", 80, "again")},
		{"a proto that is not tcp or udp", insert("sctp", 80, "x")},
		{"port 0", insert("tcp", 0, "x")},
		{"port 65536", insert("tcp", 65536, "x")},
		{"an empty label", insert("tcp", 81, "")},
		{"a label of 41 characters", insert("tcp", 82, strings.Repeat("a", 41))},
	} {
		if c.err == nil {
			t.Errorf("the table accepted %s", c.name)
		}
	}
	if err := insert("udp", 80, "same number, other protocol"); err != nil {
		t.Errorf("the same port on udp: %v", err)
	}
	// A host that is not enrolled has no labels: the foreign key is on.
	if _, err := db.Exec(`INSERT INTO port_labels (agent_id, proto, port, label, updated_at) VALUES ('a_nope', 'tcp', 1, 'x', 1)`); err == nil {
		t.Error("the table accepted a label for a host that does not exist")
	}
}
