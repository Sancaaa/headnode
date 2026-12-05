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

// Tests for tunnels between hosts (M14, D-77, D-78).

// ------------------------------------------------------------- helpers

// newTunnelWorld is the permWorld plus a second host in the Office group, db-01, with both
// Office hosts online. alice (an operator) may open a shell on both, bob (a viewer) on none.
func newTunnelWorld(t *testing.T) (w *permWorld, web, db *websocket.Conn) {
	t.Helper()
	w = newPermWorld(t)
	w.hosts["db-01"], w.secrets["db-01"] = addHostWithSecret(t, w.s.db, "db-01", w.groups["Office"])
	web = connectAgentAs(t, w, "web-01", validHello())
	db = connectAgentAs(t, w, "db-01", validHello())
	return w, web, db
}

func createTunnel(t *testing.T, w *permWorld, who string, body map[string]any) (int, tunnelView) {
	t.Helper()
	var made tunnelView
	code := sendJSON(t, w.clients[who], w.srv, "POST", "/api/tunnels", body, &made)
	return code, made
}

// tunnelBody is a valid request for a tunnel from web-01 to db-01; a test changes what it tests.
func tunnelBody(w *permWorld, srcPort int) map[string]any {
	return map[string]any{
		"src_host": w.hosts["web-01"], "src_port": srcPort,
		"dst_host": w.hosts["db-01"], "dst_port": 5432,
	}
}

type tunnelList struct {
	Tunnels  []tunnelView  `json:"tunnels"`
	Forwards []forwardView `json:"forwards"`
}

func listTunnels(t *testing.T, w *permWorld, who string) tunnelList {
	t.Helper()
	var list tunnelList
	if code := getJSON(t, w.clients[who], w.srv, "/api/tunnels", &list); code != http.StatusOK {
		t.Fatalf("%s: GET /api/tunnels = %d, want 200", who, code)
	}
	return list
}

func storedTunnel(t *testing.T, w *permWorld, id int64) tunnelRow {
	t.Helper()
	row, ok, err := w.s.loadTunnel(id)
	if err != nil || !ok {
		t.Fatalf("tunnel %d: found=%v err=%v", id, ok, err)
	}
	return row
}

// startManager runs the tunnel manager of a test with short timings, until the test ends.
func startManager(t *testing.T, w *permWorld) {
	t.Helper()
	w.s.tunnels.tick = 50 * time.Millisecond
	w.s.tunnels.startGrace = 0 // "active" the moment it is up, so a test need not wait
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go w.s.RunTunnels(ctx)
}

// answerListen plays the agent that was asked to listen: it reads the `open`, checks it, and
// dials the session, which stays up like the real listener.
func answerListen(t *testing.T, w *permWorld, host string, control *websocket.Conn, port int) *websocket.Conn {
	t.Helper()
	open := readOpen(t, control)
	var params protocol.ListenParams
	if open.Kind != protocol.KindListen || json.Unmarshal(open.Params, &params) != nil || params.Port != port {
		t.Fatalf("open = kind %q params %s, want a listen on port %d", open.Kind, open.Params, port)
	}
	// The person at the source host reads where the tunnel goes in the tray or `headnode tunnels` (D-78).
	if params.To != "db-01:5432" {
		t.Errorf("listen params to = %q, want db-01:5432", params.To)
	}
	conn, resp, err := dialAgentSession(w.srv, w.hosts[host], w.secrets[host], open.SessionID)
	if err != nil {
		t.Fatalf("dial the listen session: %v (status %d)", err, statusOf(resp))
	}
	t.Cleanup(func() { conn.CloseNow() })
	return conn
}

// ------------------------------------------------------------- creating

func TestCreateTunnelNeedsAShellOnBothHosts(t *testing.T) {
	w, _, _ := newTunnelWorld(t)

	cases := []struct {
		who  string
		port int
		want int
		why  string
	}{
		{"alice", 15001, http.StatusCreated, "an operator may open a shell on both hosts"},
		{"root", 15002, http.StatusCreated, "an administrator may"},
		{"bob", 15003, http.StatusForbidden, "a viewer sees the hosts but may not open a shell: that is what a tunnel is"},
		{"carol", 15004, http.StatusNotFound, "a member of another group does not see the hosts at all"},
		{"dave", 15005, http.StatusNotFound, "a user without a group neither"},
	}
	for _, c := range cases {
		if code, _ := createTunnel(t, w, c.who, tunnelBody(w, c.port)); code != c.want {
			t.Errorf("%s: status = %d, want %d (%s)", c.who, code, c.want, c.why)
		}
	}

	// One end in a group the user has no shell in is enough to refuse.
	body := tunnelBody(w, 15006)
	body["dst_host"] = w.hosts["lab-01"]
	if code, _ := createTunnel(t, w, "alice", body); code != http.StatusNotFound {
		t.Errorf("alice to a host of the Lab group: status = %d, want 404", code)
	}
}

func TestCreateTunnelValidatesTheRequest(t *testing.T) {
	w, _, _ := newTunnelWorld(t)
	longNote := strings.Repeat("x", maxTunnelNote+1)

	cases := []struct {
		name   string
		change func(b map[string]any)
	}{
		{"the same host at both ends", func(b map[string]any) { b["dst_host"] = b["src_host"] }},
		{"a port of 0", func(b map[string]any) { b["src_port"] = 0 }},
		{"a port above 65535", func(b map[string]any) { b["dst_port"] = 65536 }},
		{"a lifetime that is not offered", func(b map[string]any) { b["expires_in"] = "2h" }},
		{"a note with a line break", func(b map[string]any) { b["note"] = "a\nb" }},
		{"a note that is too long", func(b map[string]any) { b["note"] = longNote }},
		{"no destination", func(b map[string]any) { delete(b, "dst_host") }},
	}
	for _, c := range cases {
		body := tunnelBody(w, 15010)
		c.change(body)
		if code, _ := createTunnel(t, w, "alice", body); code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", c.name, code)
		}
	}
	if n := count(t, w.s.db, `SELECT COUNT(*) FROM tunnels`); n != 0 {
		t.Errorf("%d tunnels stored after only bad requests, want 0", n)
	}
}

func TestCreateTunnelRefusesAPortAlreadyUsedAndAnOldAgent(t *testing.T) {
	w, _, _ := newTunnelWorld(t)

	if code, _ := createTunnel(t, w, "alice", tunnelBody(w, 15020)); code != http.StatusCreated {
		t.Fatalf("first tunnel: status = %d, want 201", code)
	}
	// The agent cannot listen twice on one port, so the second is refused here, with a reason.
	if code, _ := createTunnel(t, w, "alice", tunnelBody(w, 15020)); code != http.StatusConflict {
		t.Errorf("same source port again: status = %d, want 409", code)
	}

	// An agent from before M14 does not know `listen`: the user is told to update it.
	mustExec(t, w.s.db, `UPDATE agents SET version = '0.13.3' WHERE id = ?`, w.hosts["db-01"])
	if code, _ := createTunnel(t, w, "alice", tunnelBody(w, 15021)); code != http.StatusBadRequest {
		t.Errorf("a destination on agent 0.13.3: status = %d, want 400", code)
	}
}

func TestCreateTunnelIsAudited(t *testing.T) {
	w, _, _ := newTunnelWorld(t)
	body := tunnelBody(w, 15030)
	body["note"] = "secret note"
	code, made := createTunnel(t, w, "alice", body)
	if code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", code)
	}
	if made.State != tunnelEnabled || made.CreatedByName != "alice" || made.ExpiresAt == nil {
		t.Errorf("created tunnel = %+v, want enabled, made by alice, with the default expiry", made)
	}
	found := false
	for _, r := range auditRows(t, w.s.db) {
		if r.Action != "tunnel_create" {
			continue
		}
		found = true
		if !strings.Contains(r.Detail, "web-01:15030 -> db-01:5432") {
			t.Errorf("audit detail = %q, want the two ends", r.Detail)
		}
		if strings.Contains(r.Detail, "secret note") {
			t.Errorf("audit detail = %q: the free-text note must stay out of the log", r.Detail)
		}
	}
	if !found {
		t.Error("no tunnel_create line in the audit log")
	}
}

// ------------------------------------------------------------- seeing and changing

func TestTunnelListShowsOnlyTunnelsOfHostsWithAShell(t *testing.T) {
	w, _, _ := newTunnelWorld(t)
	if code, _ := createTunnel(t, w, "alice", tunnelBody(w, 15040)); code != http.StatusCreated {
		t.Fatal("setup: tunnel not created")
	}

	for who, want := range map[string]int{"alice": 1, "root": 1, "bob": 0, "carol": 0, "dave": 0} {
		if got := len(listTunnels(t, w, who).Tunnels); got != want {
			t.Errorf("%s sees %d tunnels, want %d", who, got, want)
		}
	}
	// A tunnel a user may not see does not exist for them: 404, not 403 (D-24).
	id := listTunnels(t, w, "alice").Tunnels[0].ID
	if code := sendJSON(t, w.clients["bob"], w.srv, "DELETE", "/api/tunnels/"+strconv.FormatInt(id, 10), nil, nil); code != http.StatusNotFound {
		t.Errorf("bob deleting a tunnel he cannot see: status = %d, want 404", code)
	}
}

func TestOnlyTheCreatorOrAnAdminChangesATunnel(t *testing.T) {
	w, _, _ := newTunnelWorld(t)
	// root makes it, so alice (who can see it) is neither its creator nor an administrator.
	code, made := createTunnel(t, w, "root", tunnelBody(w, 15050))
	if code != http.StatusCreated {
		t.Fatalf("setup: status = %d", code)
	}
	path := "/api/tunnels/" + strconv.FormatInt(made.ID, 10)

	if code := sendJSON(t, w.clients["alice"], w.srv, "PATCH", path, map[string]any{"note": "mine now"}, nil); code != http.StatusForbidden {
		t.Errorf("alice changing root's note: status = %d, want 403", code)
	}
	if code := sendJSON(t, w.clients["alice"], w.srv, "DELETE", path, nil, nil); code != http.StatusForbidden {
		t.Errorf("alice deleting root's tunnel: status = %d, want 403", code)
	}
	var changed tunnelView
	if code := sendJSON(t, w.clients["root"], w.srv, "PATCH", path, map[string]any{"note": "  for the backup  "}, &changed); code != http.StatusOK || changed.Note != "for the backup" {
		t.Errorf("root changing the note: status = %d, note = %q, want 200 and the trimmed note", code, changed.Note)
	}
	if code := sendJSON(t, w.clients["root"], w.srv, "DELETE", path, nil, nil); code != http.StatusNoContent {
		t.Errorf("root deleting: status = %d, want 204", code)
	}
	if _, ok, _ := w.s.loadTunnel(made.ID); ok {
		t.Error("the tunnel is still stored after it was deleted")
	}
	if !hasAudit(t, w.s, "tunnel_delete") {
		t.Error("no tunnel_delete line in the audit log")
	}
}

// ------------------------------------------------------------- stopped at the host

func TestStoppedAtHostStaysStoppedUntilEnabled(t *testing.T) {
	w, web, _ := newTunnelWorld(t)
	_, made := createTunnel(t, w, "alice", tunnelBody(w, 15060))
	path := "/api/tunnels/" + strconv.FormatInt(made.ID, 10)

	// The person at web-01 closed every tunnel there (D-78).
	sendMessage(t, web, protocol.TypeTunnelStop, nil)
	waitFor(t, "the tunnel to be stopped at the host", func() bool { return storedTunnel(t, w, made.ID).State == tunnelStoppedAtHost })
	if !hasAudit(t, w.s, "tunnel_stop_host") {
		t.Error("no tunnel_stop_host line in the audit log")
	}
	list := listTunnels(t, w, "alice")
	if got := list.Tunnels[0]; got.Status != "stopped_at_host" || !strings.Contains(got.StatusText, "web-01") {
		t.Errorf("status = %q (%q), want stopped_at_host naming the host", got.Status, got.StatusText)
	}

	// The manager does not bring it back by itself: only a person does.
	w.s.tunnels.reconcile()
	if got := storedTunnel(t, w, made.ID).State; got != tunnelStoppedAtHost {
		t.Errorf("state after a look by the manager = %q, want it left stopped_at_host", got)
	}

	if code := sendJSON(t, w.clients["bob"], w.srv, "POST", path+"/enable", nil, nil); code != http.StatusNotFound {
		t.Errorf("bob enabling: status = %d, want 404", code)
	}
	if code := sendJSON(t, w.clients["alice"], w.srv, "POST", path+"/enable", nil, nil); code != http.StatusOK {
		t.Fatalf("alice enabling: status = %d, want 200", code)
	}
	if got := storedTunnel(t, w, made.ID); got.State != tunnelEnabled || got.Reason != "" {
		t.Errorf("after enabling: state %q reason %q, want enabled and no reason", got.State, got.Reason)
	}
	if code := sendJSON(t, w.clients["alice"], w.srv, "POST", path+"/enable", nil, nil); code != http.StatusConflict {
		t.Errorf("enabling an enabled tunnel: status = %d, want 409", code)
	}
}

func TestAnExpiredTunnelIsDisabledAndCannotBeEnabled(t *testing.T) {
	w, _, _ := newTunnelWorld(t)
	_, made := createTunnel(t, w, "alice", tunnelBody(w, 15070))
	mustExec(t, w.s.db, `UPDATE tunnels SET expires_at = ? WHERE id = ?`, time.Now().Add(-time.Minute).Unix(), made.ID)

	w.s.tunnels.reconcile() // the manager need not run for this: one look is enough
	got := storedTunnel(t, w, made.ID)
	if got.State != tunnelDisabled || got.Reason != reasonExpired {
		t.Fatalf("state %q reason %q, want disabled and %q", got.State, got.Reason, reasonExpired)
	}
	if v := listTunnels(t, w, "alice").Tunnels[0]; v.Status != "expired" {
		t.Errorf("status = %q, want expired", v.Status)
	}
	if !hasAudit(t, w.s, "tunnel_disable") {
		t.Error("no tunnel_disable line in the audit log")
	}
	path := "/api/tunnels/" + strconv.FormatInt(made.ID, 10) + "/enable"
	if code := sendJSON(t, w.clients["alice"], w.srv, "POST", path, nil, nil); code != http.StatusConflict {
		t.Errorf("enabling an expired tunnel: status = %d, want 409", code)
	}
}

func TestRefreshingAnExpiredTunnelReenablesItWithNewExpiry(t *testing.T) {
	w, _, _ := newTunnelWorld(t)
	_, made := createTunnel(t, w, "alice", tunnelBody(w, 15075))
	refreshPath := "/api/tunnels/" + strconv.FormatInt(made.ID, 10) + "/refresh"

	// A tunnel that has not expired cannot be refreshed.
	if code := sendJSON(t, w.clients["alice"], w.srv, "POST", refreshPath, map[string]string{"expires_in": "1d"}, nil); code != http.StatusConflict {
		t.Errorf("refreshing an active tunnel: status = %d, want 409", code)
	}

	mustExec(t, w.s.db, `UPDATE tunnels SET expires_at = ? WHERE id = ?`, time.Now().Add(-time.Minute).Unix(), made.ID)
	w.s.tunnels.reconcile()

	if code := sendJSON(t, w.clients["alice"], w.srv, "POST", refreshPath, map[string]string{"expires_in": "2w"}, nil); code != http.StatusBadRequest {
		t.Errorf("invalid expires_in: status = %d, want 400", code)
	}
	if code := sendJSON(t, w.clients["bob"], w.srv, "POST", refreshPath, map[string]string{"expires_in": "1d"}, nil); code != http.StatusNotFound {
		t.Errorf("bob refreshing: status = %d, want 404", code)
	}

	var refreshed tunnelView
	before := time.Now()
	if code := sendJSON(t, w.clients["alice"], w.srv, "POST", refreshPath, map[string]string{"expires_in": "1d"}, &refreshed); code != http.StatusOK {
		t.Fatalf("alice refreshing: status = %d, want 200", code)
	}
	if refreshed.State != tunnelEnabled || refreshed.Reason != "" || refreshed.Status == "expired" {
		t.Fatalf("after refresh: state=%q reason=%q status=%q, want enabled and not expired", refreshed.State, refreshed.Reason, refreshed.Status)
	}
	if refreshed.ExpiresAt == nil || refreshed.ExpiresAt.Before(before.Add(23*time.Hour)) {
		t.Errorf("expires_at = %v, want ~24h from now", refreshed.ExpiresAt)
	}
	if !hasAudit(t, w.s, "tunnel_refresh") {
		t.Error("no tunnel_refresh line in the audit log")
	}

	// Also works when expires_at passed before the reconciler ticked, and "never" clears expiry.
	mustExec(t, w.s.db, `UPDATE tunnels SET expires_at = ? WHERE id = ?`, time.Now().Add(-time.Second).Unix(), made.ID)
	var never tunnelView
	if code := sendJSON(t, w.clients["alice"], w.srv, "POST", refreshPath, map[string]string{"expires_in": "never"}, &never); code != http.StatusOK {
		t.Fatalf("alice refreshing to never: status = %d, want 200", code)
	}
	if never.ExpiresAt != nil {
		t.Errorf("expires_at = %v, want nil for never", never.ExpiresAt)
	}

	// A tunnel stopped at its host uses Enable, not Refresh.
	mustExec(t, w.s.db, `UPDATE tunnels SET state = ?, reason = 'stopped at web-01' WHERE id = ?`, tunnelStoppedAtHost, made.ID)
	if code := sendJSON(t, w.clients["alice"], w.srv, "POST", refreshPath, map[string]string{"expires_in": "8h"}, nil); code != http.StatusConflict {
		t.Errorf("refreshing a stopped_at_host tunnel: status = %d, want 409", code)
	}
}

func TestRefreshingTransfersTheRightToTheRefresher(t *testing.T) {
	w, _, _ := newTunnelWorld(t)
	_, made := createTunnel(t, w, "alice", tunnelBody(w, 15076))
	mustExec(t, w.s.db, `UPDATE tunnels SET expires_at = ? WHERE id = ?`, time.Now().Add(-time.Minute).Unix(), made.ID)
	w.s.tunnels.reconcile()

	// Remove alice's shell role; only an admin can refresh it now, taking ownership of the check.
	alice := userIDOf(t, w.s.db, "alice")
	groupPath := "/api/groups/" + strconv.FormatInt(w.groups["Office"], 10) + "/members/" + strconv.FormatInt(alice, 10)
	if code := sendJSON(t, w.clients["root"], w.srv, "DELETE", groupPath, nil, nil); code != http.StatusNoContent {
		t.Fatalf("removing alice: status = %d, want 204", code)
	}

	refreshPath := "/api/tunnels/" + strconv.FormatInt(made.ID, 10) + "/refresh"
	if code := sendJSON(t, w.clients["root"], w.srv, "POST", refreshPath, map[string]string{"expires_in": "8h"}, nil); code != http.StatusOK {
		t.Fatalf("root refreshing: status = %d, want 200", code)
	}
	if got := storedTunnel(t, w, made.ID).CreatedBy; got != userIDOf(t, w.s.db, "root") {
		t.Errorf("created_by = %d after root refreshed it, want root", got)
	}
}

// ------------------------------------------------------------- the right to it

func TestLosingTheShellRoleDisablesTheTunnelAndEndsItsListener(t *testing.T) {
	w, web, _ := newTunnelWorld(t)
	startManager(t, w)
	_, made := createTunnel(t, w, "alice", tunnelBody(w, 15080))
	listen := answerListen(t, w, "web-01", web, 15080)

	// root takes alice out of the group: from then on she may not open a shell on either host.
	alice := userIDOf(t, w.s.db, "alice")
	path := "/api/groups/" + strconv.FormatInt(w.groups["Office"], 10) + "/members/" + strconv.FormatInt(alice, 10)
	if code := sendJSON(t, w.clients["root"], w.srv, "DELETE", path, nil, nil); code != http.StatusNoContent {
		t.Fatalf("removing alice from the group: status = %d, want 204", code)
	}

	if err := readError(listen); err == nil {
		t.Error("the listen session is still open after its creator lost the role")
	}
	waitFor(t, "the tunnel to be disabled", func() bool { return storedTunnel(t, w, made.ID).State == tunnelDisabled })
	if got := storedTunnel(t, w, made.ID).Reason; !strings.Contains(got, "no longer") {
		t.Errorf("reason = %q, want it to say the creator may no longer open a shell", got)
	}
	// It stays disabled: the manager does not bring it up again for a person who may not have it.
	time.Sleep(200 * time.Millisecond)
	if got := storedTunnel(t, w, made.ID).State; got != tunnelDisabled {
		t.Errorf("state later = %q, want it to stay disabled", got)
	}
}

func TestEnablingTransfersTheRightToTheEnabler(t *testing.T) {
	w, _, _ := newTunnelWorld(t)
	_, made := createTunnel(t, w, "alice", tunnelBody(w, 15090))
	mustExec(t, w.s.db, `UPDATE tunnels SET state = 'disabled', reason = 'test' WHERE id = ?`, made.ID)

	// An administrator brings it back: from now on it is their right that is checked, so it
	// is not disabled again at the next look because of whatever happened to alice.
	path := "/api/tunnels/" + strconv.FormatInt(made.ID, 10) + "/enable"
	if code := sendJSON(t, w.clients["root"], w.srv, "POST", path, nil, nil); code != http.StatusOK {
		t.Fatalf("root enabling: status = %d, want 200", code)
	}
	if got := storedTunnel(t, w, made.ID).CreatedBy; got != userIDOf(t, w.s.db, "root") {
		t.Errorf("created_by = %d after root enabled it, want root", got)
	}
}

// ------------------------------------------------------------- the bridge

func TestStoredTunnelCarriesAConnection(t *testing.T) {
	w, web, db := newTunnelWorld(t)
	startManager(t, w)
	code, made := createTunnel(t, w, "alice", tunnelBody(w, 15100))
	if code != http.StatusCreated {
		t.Fatalf("setup: status = %d", code)
	}

	// 1. The server asks the source host to listen, and the agent says so by dialing.
	listen := answerListen(t, w, "web-01", web, 15100)
	waitFor(t, "the tunnel to be active", func() bool {
		v := listTunnels(t, w, "alice").Tunnels
		return len(v) == 1 && v[0].Status == "active"
	})

	// 2. Somebody connected to port 15100 on web-01: the agent reports it.
	incoming, _ := json.Marshal(protocol.Incoming{Type: protocol.TypeIncoming, Conn: 7})
	writeFrame(t, listen, websocket.MessageText, string(incoming))

	// 3. The server asks web-01 for that connection and db-01 to dial its own 5432.
	rOpen := readOpen(t, web)
	var rparams protocol.RConnParams
	if rOpen.Kind != protocol.KindRConn || json.Unmarshal(rOpen.Params, &rparams) != nil || rparams.Conn != 7 {
		t.Fatalf("open on the source = kind %q params %s, want rconn for connection 7", rOpen.Kind, rOpen.Params)
	}
	dOpen := readOpen(t, db)
	var dparams protocol.TunnelParams
	if dOpen.Kind != protocol.KindTunnel || json.Unmarshal(dOpen.Params, &dparams) != nil || dparams.Target != "127.0.0.1:5432" {
		t.Fatalf("open on the destination = kind %q params %s, want a tunnel to 127.0.0.1:5432", dOpen.Kind, dOpen.Params)
	}
	src, _, err := dialAgentSession(w.srv, w.hosts["web-01"], w.secrets["web-01"], rOpen.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { src.CloseNow() })
	dst, _, err := dialAgentSession(w.srv, w.hosts["db-01"], w.secrets["db-01"], dOpen.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dst.CloseNow() })

	// 4. What one side sends arrives on the other, and back.
	writeFrame(t, src, websocket.MessageBinary, "SELECT 1")
	if _, got := readFrame(t, dst); got != "SELECT 1" {
		t.Errorf("the destination received %q, want what the source sent", got)
	}
	writeFrame(t, dst, websocket.MessageBinary, "1 row")
	if _, got := readFrame(t, src); got != "1 row" {
		t.Errorf("the source received %q, want what the destination sent", got)
	}
	if v := listTunnels(t, w, "alice").Tunnels[0]; v.Connections != 1 {
		t.Errorf("connections = %d while one is open, want 1", v.Connections)
	}

	// 5. Deleting the tunnel ends the connection at once, not at the next look.
	path := "/api/tunnels/" + strconv.FormatInt(made.ID, 10)
	if code := sendJSON(t, w.clients["alice"], w.srv, "DELETE", path, nil, nil); code != http.StatusNoContent {
		t.Fatalf("deleting: status = %d, want 204", code)
	}
	if readError(src) == nil || readError(listen) == nil {
		t.Error("a session of the tunnel is still open after it was deleted")
	}
}

// ------------------------------------------------------------- what a host listens on

func TestListenersAreGivenOnlyToUsersWhoMayOpenAShell(t *testing.T) {
	w, web, _ := newTunnelWorld(t)
	sendMessage(t, web, protocol.TypeHeartbeat, protocol.Heartbeat{Listeners: []protocol.Listener{
		{Proto: "tcp", Addr: "127.0.0.1", Port: 5432, Name: "postgres"},
		{Proto: "tcp", Addr: "0.0.0.0", Port: 22, Name: "sshd"},
		{Proto: "udp", Addr: "192.168.1.5", Port: 53},
	}})
	webID := w.hosts["web-01"]
	waitFor(t, "the listeners to be stored", func() bool { return len(w.s.agents.listeners(webID)) == 3 })

	var asAlice host
	if code := getJSON(t, w.clients["alice"], w.srv, "/api/hosts/"+webID, &asAlice); code != http.StatusOK {
		t.Fatalf("alice: status = %d", code)
	}
	reach := map[int]string{}
	for _, l := range asAlice.Listeners {
		reach[l.Port] = l.Reach
	}
	want := map[int]string{5432: "host", 22: "network", 53: "address"}
	for port, r := range want {
		if reach[port] != r {
			t.Errorf("alice: port %d reach = %q, want %q", port, reach[port], r)
		}
	}

	// A viewer sees the host and no listeners: they say which services run there.
	var asBob host
	if code := getJSON(t, w.clients["bob"], w.srv, "/api/hosts/"+webID, &asBob); code != http.StatusOK {
		t.Fatalf("bob: status = %d", code)
	}
	if len(asBob.Listeners) != 0 {
		t.Errorf("bob was given %d listeners, want none", len(asBob.Listeners))
	}
	if asBob.Heartbeat != nil && len(asBob.Heartbeat.Listeners) != 0 {
		t.Error("bob: the heartbeat in the host object carries the listeners")
	}
}

func TestReachOf(t *testing.T) {
	for addr, want := range map[string]string{
		"127.0.0.1": "host", "::1": "host",
		"0.0.0.0": "network", "::": "network",
		"192.168.1.5": "address", "fe80::1": "address",
		"not an address": "address",
	} {
		if got := reachOf(addr); got != want {
			t.Errorf("reachOf(%q) = %q, want %q", addr, got, want)
		}
	}
}

// ------------------------------------------------------------- sessions without a login

// A session the server opened for a stored tunnel belongs to the tunnel, not to a login, so
// "sign out everywhere else" must leave it alone while it ends a person's other sessions.
func TestSigningOutElsewhereLeavesStoredTunnelSessionsAlone(t *testing.T) {
	s := New(openTestDB(t))
	login, err := s.sessions.create(1, "h", protocol.KindShell, actionShell, "", "other-login")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := s.sessions.create(1, "h", protocol.KindListen, actionShell, "", "")
	if err != nil {
		t.Fatal(err)
	}

	if n := s.sessions.endOtherWebSessions(1, "this-login"); n != 1 {
		t.Errorf("ended %d sessions, want only the one of the other login", n)
	}
	select {
	case <-login.done:
	default:
		t.Error("the session of the other login is still open")
	}
	select {
	case <-stored.done:
		t.Error("the session of a stored tunnel was ended by signing out elsewhere")
	default:
	}
}
