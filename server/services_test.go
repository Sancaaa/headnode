package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"headnode/protocol"
)

// Tests for the Services tab's server side (M16, D-82, D-91): who may open the session, what is
// audited, the Watched list, what the agent is told, and the alert rule.

// ------------------------------------------------------------- helpers

// servicesHello is the hello of an agent 0.15.0 on a Linux host that runs systemd, as the
// given account.
func servicesHello(account string) protocol.Hello {
	h := validHello()
	h.AgentVersion = "0.15.0"
	h.User = account
	h.Services = true
	return h
}

// connectServicesAgent connects a host whose agent can serve the tab, and reads the watch_set
// the server sends at once (D-82), which it returns.
func connectServicesAgent(t *testing.T, w *permWorld, host, account string) (*websocket.Conn, []string) {
	t.Helper()
	control := connectAgentAs(t, w, host, servicesHello(account))
	return control, readWatchSet(t, control)
}

// readWatchSet reads the next control message the server sends, which must be a watch_set.
func readWatchSet(t *testing.T, control *websocket.Conn) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, data, err := control.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var env protocol.Envelope
	if err := json.Unmarshal(data, &env); err != nil || env.Type != protocol.TypeWatchSet {
		t.Fatalf("control message = %s, want a watch_set (err %v)", data, err)
	}
	var set protocol.WatchSet
	if err := json.Unmarshal(env.Data, &set); err != nil {
		t.Fatal(err)
	}
	if set.Units == nil {
		t.Fatalf("watch_set = %s: the list must be [] and not null", data)
	}
	return set.Units
}

func openServicesSessionFor(t *testing.T, w *permWorld, who, host string, control *websocket.Conn) string {
	t.Helper()
	code, id := openSession(t, w.clients[who], w.srv, w.hosts[host], map[string]any{"kind": "services"})
	if code != http.StatusCreated {
		t.Fatalf("%s opening a services session on %s: status = %d", who, host, code)
	}
	readOpen(t, control)
	return id
}

func watchPath(w *permWorld, host, unit string) string {
	return "/api/hosts/" + w.hosts[host] + "/watched/" + unit
}

func watchedList(t *testing.T, w *permWorld, who, host string) (int, []string) {
	t.Helper()
	var reply struct {
		Units []string `json:"units"`
	}
	code := getJSON(t, w.clients[who], w.srv, "/api/hosts/"+w.hosts[host]+"/watched", &reply)
	return code, reply.Units
}

// serviceRows are the audit lines of the Services tab, in order.
func serviceRows(t *testing.T, s *Server) []auditRow {
	t.Helper()
	var out []auditRow
	for _, r := range auditRows(t, s.db) {
		if strings.HasPrefix(r.Action, "service_") {
			out = append(out, r)
		}
	}
	return out
}

var heartbeatCounter uint64 // makes each test heartbeat different, so that a test can wait for it

// sendUnits sends a heartbeat that carries these states and waits until the server has it.
func sendUnits(t *testing.T, w *permWorld, host string, conn *websocket.Conn, units map[string]string) {
	t.Helper()
	heartbeatCounter++
	sendHeartbeat(t, w, host, conn, protocol.Heartbeat{
		DiskUsed: 10, DiskTotal: 100, MemUsed: heartbeatCounter, MemTotal: 1 << 40, Units: units,
	})
}

func pin(t *testing.T, w *permWorld, host, unit string) {
	t.Helper()
	mustExec(t, w.s.db, `INSERT INTO watched_services (agent_id, unit) VALUES (?, ?)`, w.hosts[host], unit)
}

// ------------------------------------------------------------- the session

// The list of services and the logs say what runs on the host, so the tab needs the role of a
// shell, like the Docker tab, and the agent's own check decides about changes.
func TestOpenServicesSessionNeedsTheRoleOfAShell(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]
	control, _ := connectServicesAgent(t, w, "web-01", "root")
	request := map[string]any{"kind": "services", "params": map[string]any{"anything": "ignored"}}

	for _, who := range []string{"alice", "root"} { // an operator, and an administrator
		code, id := openSession(t, w.clients[who], w.srv, web, request)
		if code != http.StatusCreated || !strings.HasPrefix(id, "s_") {
			t.Fatalf("%s: status = %d, id = %q, want 201 and an s_ id", who, code, id)
		}
		open := readOpen(t, control)
		if open.SessionID != id || open.Kind != protocol.KindServices {
			t.Errorf("%s: the agent got %+v, want a services session %s", who, open, id)
		}
		if strings.Contains(string(open.Params), "anything") {
			t.Errorf("%s: the browser's params reached the agent: %s", who, open.Params)
		}
	}
	// The agent changes services as itself (root) or not at all: no run_as for this kind.
	withRunAs := map[string]any{"kind": "services", "params": map[string]any{"run_as": "app1"}}
	if code, _ := openSession(t, w.clients["root"], w.srv, web, withRunAs); code != http.StatusBadRequest {
		t.Errorf("run_as: status = %d, want 400", code)
	}
	// bob is a viewer: he sees the host, and not what runs on it.
	if code, _ := openSession(t, w.clients["bob"], w.srv, web, request); code != http.StatusForbidden {
		t.Errorf("viewer: status = %d, want 403", code)
	}
	for _, who := range []string{"carol", "dave"} { // they cannot see the host at all
		if code, _ := openSession(t, w.clients[who], w.srv, web, request); code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", who, code)
		}
	}
	for _, r := range auditRows(t, w.s.db) {
		if r.Action == "session_open" && r.Detail != "kind=services" {
			t.Errorf("session_open detail = %q, want kind=services", r.Detail)
		}
	}
}

func TestOpenServicesSessionOnAHostThatCannotServeIt(t *testing.T) {
	w := newPermWorld(t)
	root := w.clients["root"]

	// Offline: the same answer as for every other kind.
	if code, _ := openSession(t, root, w.srv, w.hosts["web-01"], map[string]any{"kind": "services"}); code != http.StatusConflict {
		t.Errorf("offline host: status = %d, want 409", code)
	}
	// Online, but its hello does not say systemd (an agent older than 0.15.0, or a host without it).
	connectAgent(t, w.s, w.srv, w.hosts["web-01"], w.secrets["web-01"])
	if code, _ := openSession(t, root, w.srv, w.hosts["web-01"], map[string]any{"kind": "services"}); code != http.StatusBadRequest {
		t.Errorf("host without systemd: status = %d, want 400", code)
	}
	// A Windows agent cannot claim it either: the server does not believe `services` from one.
	hello := servicesHello("root")
	hello.OS = "windows"
	connectAgentAs(t, w, "lab-01", hello)
	if code, _ := openSession(t, root, w.srv, w.hosts["lab-01"], map[string]any{"kind": "services"}); code != http.StatusBadRequest {
		t.Errorf("windows host: status = %d, want 400", code)
	}
}

// ------------------------------------------------------------- what the page is told

func TestHostListSaysWhoMayUseTheServicesTab(t *testing.T) {
	w := newPermWorld(t)
	connectServicesAgent(t, w, "web-01", "root")

	type hostFlags struct {
		ID           string `json:"id"`
		CanServices  bool   `json:"can_services"`
		ServicesRoot bool   `json:"services_root"`
	}
	flags := func(who string) hostFlags {
		var hosts []hostFlags
		if code := getJSON(t, w.clients[who], w.srv, "/api/hosts", &hosts); code != http.StatusOK {
			t.Fatalf("%s: status = %d", who, code)
		}
		for _, h := range hosts {
			if h.ID == w.hosts["web-01"] {
				return h
			}
		}
		t.Fatalf("%s does not see web-01", who)
		return hostFlags{}
	}
	if f := flags("alice"); !f.CanServices || !f.ServicesRoot {
		t.Errorf("an operator on a root agent: %+v, want the tab and Restart", f)
	}
	if f := flags("root"); !f.CanServices || !f.ServicesRoot {
		t.Errorf("an administrator on a root agent: %+v", f)
	}
	// A viewer is told nothing about it, not even that the agent is root.
	if f := flags("bob"); f.CanServices || f.ServicesRoot {
		t.Errorf("a viewer: %+v, want neither", f)
	}

	// The same host with an agent that is not root: the tab, and no Restart.
	connectServicesAgent(t, w, "web-01", "hn-agent")
	waitFor(t, "the new hello", func() bool { return !flags("alice").ServicesRoot })
	if f := flags("alice"); !f.CanServices || f.ServicesRoot {
		t.Errorf("an operator on a non-root agent: %+v, want the tab and no Restart", f)
	}
}

// M17, D-93: the services root allowed on a host with a non-root agent are for the people who may
// use the tab. A viewer is not told, and nobody finds them in `info`.
func TestAllowedServicesAreOnlyForPeopleWhoMayUseTheTab(t *testing.T) {
	w := newPermWorld(t)
	hello := servicesHello("hn-agent")
	// Dirty on purpose: a name that is not one service, a repeat and a template.
	hello.ServiceControl = []string{"caddy", "ssh", "caddy", "../etc/passwd", "getty@.service", "-h"}
	connectAgentAs(t, w, "web-01", hello)

	type host struct {
		ID              string          `json:"id"`
		ServicesControl []string        `json:"services_control"`
		Info            json.RawMessage `json:"info"`
	}
	find := func(who string) host {
		var hosts []host
		if code := getJSON(t, w.clients[who], w.srv, "/api/hosts", &hosts); code != http.StatusOK {
			t.Fatalf("%s: status = %d", who, code)
		}
		for _, h := range hosts {
			if h.ID == w.hosts["web-01"] {
				return h
			}
		}
		t.Fatalf("%s does not see web-01", who)
		return host{}
	}

	for _, who := range []string{"alice", "root"} {
		h := find(who)
		if got := strings.Join(h.ServicesControl, ","); got != "caddy,ssh" {
			t.Errorf("%s: services_control = %q, want caddy,ssh cleaned", who, got)
		}
		if strings.Contains(string(h.Info), "service_control") {
			t.Errorf("%s: info has the list: %s", who, h.Info)
		}
	}
	if h := find("bob"); len(h.ServicesControl) != 0 || strings.Contains(string(h.Info), "service_control") {
		t.Errorf("a viewer was told: %+v", h)
	}
}

func TestCleanServiceControl(t *testing.T) {
	if got := cleanServiceControl([]string{"caddy"}, false); got != nil {
		t.Errorf("a host without systemd: %v", got)
	}
	if got := cleanServiceControl(nil, true); len(got) != 0 {
		t.Errorf("nothing: %v", got)
	}
	var many []string
	for i := 0; i < protocol.MaxWatched+10; i++ {
		many = append(many, "unit"+strconv.Itoa(i))
	}
	if got := cleanServiceControl(many, true); len(got) != protocol.MaxWatched {
		t.Errorf("%d kept, want %d", len(got), protocol.MaxWatched)
	}
}

// The states of the watched services say what runs on the host: like the listening ports, they
// are not in the host list for anybody.
func TestWatchedStatesAreNotInTheHostList(t *testing.T) {
	w := newPermWorld(t)
	control, _ := connectServicesAgent(t, w, "web-01", "root")
	sendUnits(t, w, "web-01", control, map[string]string{"caddy": "failed"})

	for _, who := range []string{"alice", "bob", "root"} {
		var hosts []struct {
			ID        string              `json:"id"`
			Heartbeat *protocol.Heartbeat `json:"heartbeat"`
		}
		if code := getJSON(t, w.clients[who], w.srv, "/api/hosts", &hosts); code != http.StatusOK {
			t.Fatalf("%s: status = %d", who, code)
		}
		for _, h := range hosts {
			if h.ID == w.hosts["web-01"] && (h.Heartbeat == nil || h.Heartbeat.Units != nil) {
				t.Errorf("%s: heartbeat = %+v, want one without units", who, h.Heartbeat)
			}
		}
	}
	// The alert engine does get them.
	if got := w.s.agents.units(w.hosts["web-01"]); got["caddy"] != "failed" {
		t.Errorf("units = %v, want caddy failed", got)
	}
}

// ------------------------------------------------------------- the audit

func TestServiceChangeReportsAreAuditedUnderTheSessionsUser(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]
	control, _ := connectServicesAgent(t, w, "web-01", "root")
	labControl, _ := connectServicesAgent(t, w, "lab-01", "root")
	alice := w.user(t, "alice")
	mine := openServicesSessionFor(t, w, "alice", "web-01", control)
	labs := openServicesSessionFor(t, w, "root", "lab-01", labControl)
	dockerID := openDockerSessionFor(t, w, "alice", "web-01", control)

	send := func(c protocol.ServiceChange) { sendMessage(t, control, protocol.TypeServiceChange, c) }
	send(protocol.ServiceChange{SessionID: mine, Op: protocol.ServicesOpRestart, Unit: "caddy", Command: "systemctl restart caddy.service", OK: true})
	send(protocol.ServiceChange{SessionID: mine, Op: protocol.ServicesOpStop, Unit: "caddy", Command: "systemctl stop caddy.service", OK: false,
		Error: "Failed to stop caddy.service: Unit caddy.service not loaded.\n"})
	// Text from an agent is not trusted: a long error is cut.
	send(protocol.ServiceChange{SessionID: mine, Op: protocol.ServicesOpStart, Unit: "ssh", OK: false, Error: strings.Repeat("é", 500)})

	// Forged: a session that does not exist, one of another host, a Docker one; an operation that is
	// not a change, an unknown one, a unit that is not a service name.
	for _, bad := range []string{"s_does_not_exist", labs, dockerID, ""} {
		send(protocol.ServiceChange{SessionID: bad, Op: protocol.ServicesOpStop, Unit: "forged", OK: true})
	}
	send(protocol.ServiceChange{SessionID: mine, Op: protocol.ServicesOpLogs, Unit: "forged", OK: true})
	send(protocol.ServiceChange{SessionID: mine, Op: "format-disk", Unit: "forged", OK: true})
	send(protocol.ServiceChange{SessionID: mine, Op: protocol.ServicesOpStop, Unit: "a b; rm -rf /", OK: true})
	send(protocol.ServiceChange{SessionID: mine, Op: protocol.ServicesOpStop, Unit: "caddy.service", OK: true})
	// Messages on one connection are handled in order: once this one is recorded, the rest were looked at.
	send(protocol.ServiceChange{SessionID: mine, Op: protocol.ServicesOpStart, Unit: "last", OK: true})

	waitFor(t, "the service audit lines", func() bool { return len(serviceRows(t, w.s)) >= 4 })
	rows := serviceRows(t, w.s)
	want := []struct{ action, detail string }{
		{"service_restart", "unit=caddy"},
		{"service_stop", "unit=caddy FAILED: Failed to stop caddy.service: Unit caddy.service not loaded."},
		{"service_start", "unit=ssh FAILED: " + strings.Repeat("é", maxAuditError) + "..."},
		{"service_start", "unit=last"},
	}
	if len(rows) != len(want) {
		t.Fatalf("got %d rows, want %d: %+v", len(rows), len(want), rows)
	}
	for i, r := range rows {
		if r.Action != want[i].action || r.Detail != want[i].detail {
			t.Errorf("row %d = %s %q, want %s %q", i, r.Action, r.Detail, want[i].action, want[i].detail)
		}
		if !r.UserID.Valid || r.UserID.Int64 != alice.ID || !r.AgentID.Valid || r.AgentID.String != web {
			t.Errorf("row %d: user %v, agent %v, want alice (%d) on web-01", i, r.UserID, r.AgentID, alice.ID)
		}
	}
}

// ------------------------------------------------------------- the Watched list

func TestWatchedListNeedsTheRoleOfAShell(t *testing.T) {
	w := newPermWorld(t)

	if code, units := watchedList(t, w, "alice", "web-01"); code != http.StatusOK || units == nil || len(units) != 0 {
		t.Errorf("an empty list: status %d, %#v, want 200 and []", code, units)
	}
	// A viewer sees the host, and not what runs on it; a person who cannot see it is told it is not there.
	if code, _ := watchedList(t, w, "bob", "web-01"); code != http.StatusForbidden {
		t.Errorf("viewer reading: status = %d, want 403", code)
	}
	for _, who := range []string{"carol", "dave"} {
		if code, _ := watchedList(t, w, who, "web-01"); code != http.StatusNotFound {
			t.Errorf("%s reading: status = %d, want 404", who, code)
		}
		if code := sendJSON(t, w.clients[who], w.srv, "PUT", watchPath(w, "web-01", "caddy"), nil, nil); code != http.StatusNotFound {
			t.Errorf("%s pinning: status = %d, want 404", who, code)
		}
	}
	if code := sendJSON(t, w.clients["bob"], w.srv, "PUT", watchPath(w, "web-01", "caddy"), nil, nil); code != http.StatusForbidden {
		t.Errorf("viewer pinning: status = %d, want 403", code)
	}
	if code := sendJSON(t, w.clients["bob"], w.srv, "DELETE", watchPath(w, "web-01", "caddy"), nil, nil); code != http.StatusForbidden {
		t.Errorf("viewer unpinning: status = %d, want 403", code)
	}
	if n := count(t, w.s.db, `SELECT COUNT(*) FROM watched_services`); n != 0 {
		t.Errorf("refused requests left %d rows", n)
	}
}

func TestPinAndUnpin(t *testing.T) {
	w := newPermWorld(t)
	alice := w.user(t, "alice")

	var reply struct {
		Units []string `json:"units"`
	}
	for _, unit := range []string{"caddy", "getty@tty1", "ssh"} {
		if code := sendJSON(t, w.clients["alice"], w.srv, "PUT", watchPath(w, "web-01", unit), nil, &reply); code != http.StatusOK {
			t.Fatalf("pinning %s: status = %d", unit, code)
		}
	}
	// Pinning again is not an error, and not a second audit line.
	if code := sendJSON(t, w.clients["alice"], w.srv, "PUT", watchPath(w, "web-01", "caddy"), nil, &reply); code != http.StatusOK {
		t.Fatalf("pinning again: status = %d", code)
	}
	if strings.Join(reply.Units, ",") != "caddy,getty@tty1,ssh" {
		t.Errorf("list = %v", reply.Units)
	}
	// It is the host's own: nothing on another host.
	if code, units := watchedList(t, w, "root", "lab-01"); code != http.StatusOK || len(units) != 0 {
		t.Errorf("another host: %d %v", code, units)
	}

	// What is not the name of a service is refused and stores nothing.
	for _, bad := range []string{"caddy.service", "-h", "getty@", "a%20b", "a;b"} {
		if code := sendJSON(t, w.clients["alice"], w.srv, "PUT", watchPath(w, "web-01", bad), nil, nil); code != http.StatusBadRequest {
			t.Errorf("pinning %q: status = %d, want 400", bad, code)
		}
	}

	if code := sendJSON(t, w.clients["alice"], w.srv, "DELETE", watchPath(w, "web-01", "ssh"), nil, &reply); code != http.StatusOK || strings.Join(reply.Units, ",") != "caddy,getty@tty1" {
		t.Errorf("unpinning: status %d, list %v", code, reply.Units)
	}
	// Unpinning what is not pinned is not an error either, and not audited.
	if code := sendJSON(t, w.clients["alice"], w.srv, "DELETE", watchPath(w, "web-01", "ssh"), nil, nil); code != http.StatusOK {
		t.Errorf("unpinning again: status = %d", code)
	}

	rows := serviceRows(t, w.s)
	var got []string
	for _, r := range rows {
		got = append(got, r.Action+" "+r.Detail)
		if !r.UserID.Valid || r.UserID.Int64 != alice.ID || r.AgentID.String != w.hosts["web-01"] {
			t.Errorf("row %+v: want alice on web-01", r)
		}
	}
	want := "service_watch unit=caddy,service_watch unit=getty@tty1,service_watch unit=ssh,service_unwatch unit=ssh"
	if strings.Join(got, ",") != want {
		t.Errorf("audit = %v, want %s", got, want)
	}
}

func TestAHostWatchesAtMostFiftyServices(t *testing.T) {
	w := newPermWorld(t)
	for i := 0; i < protocol.MaxWatched; i++ {
		pin(t, w, "web-01", "unit"+strings.Repeat("x", i))
	}
	if code := sendJSON(t, w.clients["alice"], w.srv, "PUT", watchPath(w, "web-01", "one-too-many"), nil, nil); code != http.StatusConflict {
		t.Errorf("the 51st: status = %d, want 409", code)
	}
	// One that is pinned already is not "one more".
	if code := sendJSON(t, w.clients["alice"], w.srv, "PUT", watchPath(w, "web-01", "unit"), nil, nil); code != http.StatusOK {
		t.Errorf("a pinned one again: status = %d, want 200", code)
	}
	// And another host has its own fifty.
	if code := sendJSON(t, w.clients["root"], w.srv, "PUT", watchPath(w, "lab-01", "caddy"), nil, nil); code != http.StatusOK {
		t.Errorf("another host: status = %d, want 200", code)
	}
}

func TestTheWatchedListGoesWithTheHost(t *testing.T) {
	w := newPermWorld(t)
	pin(t, w, "web-01", "caddy")
	pin(t, w, "lab-01", "ssh")
	if code := sendJSON(t, w.clients["root"], w.srv, "DELETE", "/api/hosts/"+w.hosts["web-01"], nil, nil); code != http.StatusNoContent {
		t.Fatalf("deleting the host: status = %d", code)
	}
	if n := count(t, w.s.db, `SELECT COUNT(*) FROM watched_services`); n != 1 {
		t.Errorf("%d rows left, want only lab-01's", n)
	}
}

// ------------------------------------------------------------- what the agent is told

func TestTheAgentIsToldTheWatchedListAtEveryConnectionAndChange(t *testing.T) {
	w := newPermWorld(t)
	pin(t, w, "web-01", "ssh")
	pin(t, w, "web-01", "caddy")

	control, units := connectServicesAgent(t, w, "web-01", "root")
	if strings.Join(units, ",") != "caddy,ssh" {
		t.Errorf("at connect: %v, want caddy and ssh", units)
	}

	// Every change sends the whole list.
	sendJSON(t, w.clients["alice"], w.srv, "PUT", watchPath(w, "web-01", "postgresql"), nil, nil)
	if units := readWatchSet(t, control); strings.Join(units, ",") != "caddy,postgresql,ssh" {
		t.Errorf("after pinning: %v", units)
	}
	sendJSON(t, w.clients["alice"], w.srv, "DELETE", watchPath(w, "web-01", "caddy"), nil, nil)
	if units := readWatchSet(t, control); strings.Join(units, ",") != "postgresql,ssh" {
		t.Errorf("after unpinning: %v", units)
	}
	// Pinning what is pinned changes nothing, so nothing is sent: the next message is the open.
	sendJSON(t, w.clients["alice"], w.srv, "PUT", watchPath(w, "web-01", "ssh"), nil, nil)
	openServicesSessionFor(t, w, "alice", "web-01", control)

	// A host with nothing watched is told so: its agent may still hold a list from before a change
	// that was made while it was offline.
	if _, units := connectServicesAgent(t, w, "lab-01", "root"); len(units) != 0 {
		t.Errorf("an empty list at connect: %v", units)
	}
}

// An agent that cannot watch (older than 0.15.0, no systemd) would only log "unknown message".
func TestNothingIsSentToAnAgentThatCannotWatch(t *testing.T) {
	w := newPermWorld(t)
	pin(t, w, "web-01", "ssh")
	control := connectAgent(t, w.s, w.srv, w.hosts["web-01"], w.secrets["web-01"]) // its hello has no `services`

	sendJSON(t, w.clients["alice"], w.srv, "PUT", watchPath(w, "web-01", "caddy"), nil, nil)
	// The next thing the agent hears is the shell's open, so no watch_set came before it.
	code, id := openSession(t, w.clients["alice"], w.srv, w.hosts["web-01"], shellRequest(80, 24))
	if code != http.StatusCreated {
		t.Fatalf("opening a shell: status = %d", code)
	}
	if open := readOpen(t, control); open.SessionID != id {
		t.Errorf("the agent got %+v, want the shell", open)
	}
}

// ------------------------------------------------------------- the alert rule

func TestWatchedServiceDownOpensAfterAMinuteAndResolvesByItself(t *testing.T) {
	w := newPermWorld(t)
	control, _ := connectServicesAgent(t, w, "web-01", "root")
	pin(t, w, "web-01", "caddy")
	pin(t, w, "web-01", "ssh")
	now := time.Now()

	// A service that is not active is not an alert yet: it may be restarting.
	sendUnits(t, w, "web-01", control, map[string]string{"caddy": "failed", "ssh": "active"})
	w.s.alerts.evaluate(now)
	w.s.alerts.evaluate(now.Add(30 * time.Second))
	wantNoneOpen(t, w)

	w.s.alerts.evaluate(now.Add(61 * time.Second))
	w.s.alerts.evaluate(now.Add(90 * time.Second)) // a second look must not make a second alert
	a := wantOneOpen(t, w, ruleServiceDown, "web-01")
	if a.Subject != "caddy" || a.Severity != severityWarning || !strings.Contains(a.Detail, "caddy is failed") {
		t.Errorf("alert = %+v, want a warning about caddy, in words", a)
	}

	// A heartbeat that could not read the states (units absent) is "I do not know": the alert stays.
	sendUnits(t, w, "web-01", control, nil)
	w.s.alerts.evaluate(now.Add(2 * time.Minute))
	wantOneOpen(t, w, ruleServiceDown, "web-01")
	// So is one that does not mention the unit (a unit pinned a moment ago).
	sendUnits(t, w, "web-01", control, map[string]string{"ssh": "active"})
	w.s.alerts.evaluate(now.Add(3 * time.Minute))
	wantOneOpen(t, w, ruleServiceDown, "web-01")

	// Active again: resolved.
	sendUnits(t, w, "web-01", control, map[string]string{"caddy": "active", "ssh": "active"})
	w.s.alerts.evaluate(now.Add(4 * time.Minute))
	wantNoneOpen(t, w)
	if got, ok, err := w.s.loadAlert(a.ID); err != nil || !ok || !got.ResolvedAt.Valid {
		t.Errorf("the alert after it came back: %+v (found %v, err %v), want it resolved", got, ok, err)
	}
}

func TestWatchedServiceDownNeedsAWholeMinuteInARow(t *testing.T) {
	w := newPermWorld(t)
	control, _ := connectServicesAgent(t, w, "web-01", "root")
	pin(t, w, "web-01", "caddy")
	now := time.Now()

	sendUnits(t, w, "web-01", control, map[string]string{"caddy": "inactive"})
	w.s.alerts.evaluate(now)
	sendUnits(t, w, "web-01", control, map[string]string{"caddy": "active"}) // it came back: the minute starts over
	w.s.alerts.evaluate(now.Add(40 * time.Second))
	sendUnits(t, w, "web-01", control, map[string]string{"caddy": "inactive"})
	w.s.alerts.evaluate(now.Add(80 * time.Second))
	wantNoneOpen(t, w)
}

func TestUnpinningResolvesTheAlertAndAnOfflineHostKeepsIt(t *testing.T) {
	w := newPermWorld(t)
	control, _ := connectServicesAgent(t, w, "web-01", "root")
	pin(t, w, "web-01", "caddy")
	now := time.Now()

	sendUnits(t, w, "web-01", control, map[string]string{"caddy": "failed"})
	w.s.alerts.evaluate(now)
	w.s.alerts.evaluate(now.Add(2 * time.Minute))
	wantOneOpen(t, w, ruleServiceDown, "web-01")

	// A host that went offline cannot say how the service is: its own alert tells that story, and
	// this one is not resolved by silence.
	control.CloseNow()
	waitFor(t, "the host to go offline", func() bool { online, _ := w.s.agents.status(w.hosts["web-01"]); return !online })
	w.s.alerts.evaluate(now.Add(3 * time.Minute))
	if open := openAlerts(t, w); len(open) != 1 || open[0].Rule != ruleServiceDown {
		t.Fatalf("open alerts = %+v, want the service alert to stay", open)
	}

	// Nobody wants it watched any more: it is no longer an alert.
	mustExec(t, w.s.db, `DELETE FROM watched_services`)
	reconnected, _ := connectServicesAgent(t, w, "web-01", "root")
	sendUnits(t, w, "web-01", reconnected, map[string]string{"caddy": "failed"})
	w.s.alerts.evaluate(now.Add(4 * time.Minute))
	wantNoneOpen(t, w)
}

// The name of a watched service says what runs on the host: a viewer is not told, on the page or
// on Telegram (the same rule, alertAction).
func TestAServiceAlertIsOnlyForPeopleWithAShell(t *testing.T) {
	w := newPermWorld(t)
	control, _ := connectServicesAgent(t, w, "web-01", "root")
	pin(t, w, "web-01", "caddy")
	now := time.Now()
	sendUnits(t, w, "web-01", control, map[string]string{"caddy": "failed"})
	w.s.alerts.evaluate(now)
	w.s.alerts.evaluate(now.Add(2 * time.Minute))
	a := wantOneOpen(t, w, ruleServiceDown, "web-01")

	seen := func(who string) bool {
		var views []alertView
		if code := getJSON(t, w.clients[who], w.srv, "/api/alerts", &views); code != http.StatusOK {
			t.Fatalf("%s: status = %d", who, code)
		}
		return len(views) == 1
	}
	for who, want := range map[string]bool{"alice": true, "root": true, "bob": false, "carol": false, "dave": false} {
		if got := seen(who); got != want {
			t.Errorf("%s sees the alert: %v, want %v", who, got, want)
		}
	}
	// A viewer cannot ack what he is not told about, and gets the same 404 as for an alert that is not there.
	ack := func(who string) int {
		return sendJSON(t, w.clients[who], w.srv, "POST", "/api/alerts/"+strconv.FormatInt(a.ID, 10)+"/ack", nil, nil)
	}
	if code := ack("bob"); code != http.StatusNotFound {
		t.Errorf("viewer acking: status = %d, want 404", code)
	}
	if code := ack("alice"); code != http.StatusOK {
		t.Errorf("operator acking: status = %d, want 200", code)
	}

	// Telegram's recipients come from the same rule.
	if alertAction(ruleServiceDown) != actionShell || alertAction(ruleDiskFull) != actionView {
		t.Errorf("alertAction: service %q, disk %q", alertAction(ruleServiceDown), alertAction(ruleDiskFull))
	}
}
