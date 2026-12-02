package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"headnode/protocol"
)

// Tests for "run as an app account" (M13, D-73).

// connectAgentAs connects a host the way connectAgent does, but with the hello given.
func connectAgentAs(t *testing.T, w *permWorld, host string, hello protocol.Hello) *websocket.Conn {
	t.Helper()
	conn, _, err := dialAgent(w.srv, w.hosts[host], w.secrets[host])
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	sendMessage(t, conn, protocol.TypeHello, hello)
	waitFor(t, "agent to be online", func() bool { online, _ := w.s.agents.status(w.hosts[host]); return online })
	return conn
}

// runAsHelloOf is the hello of an agent 0.13.0 that can act as these accounts.
func runAsHelloOf(accounts ...string) protocol.Hello {
	h := validHello()
	h.User = "hn"
	h.RunAs = accounts
	return h
}

func shellAs(account string) map[string]any {
	return map[string]any{"kind": "shell", "params": map[string]any{"cols": 80, "rows": 24, "run_as": account}}
}

// actionRunAs is in no role, so only a global admin can have it. That is the whole of
// "admins only" (D-73): if somebody adds it to a role, this test says so.
func TestRunAsIsForAdminsOnly(t *testing.T) {
	for role, actions := range rolePermissions {
		if actions[actionRunAs] || roleAllows(role, actionRunAs) {
			t.Errorf("the %s role has run_as: it must be admin-only", role)
		}
	}

	w := newPermWorld(t)
	for _, c := range []struct {
		who, host string
		want      bool
	}{
		{"root", "web-01", true},
		{"root", "orphan", true},   // an admin, even on a host in no group
		{"alice", "web-01", false}, // an operator may use a shell, and still not run as
		{"bob", "web-01", false},   // a viewer
		{"carol", "lab-01", false},
		{"dave", "web-01", false},
	} {
		got, err := w.s.can(w.user(t, c.who), w.hosts[c.host], actionRunAs)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("can(%s, %s, run_as) = %v, want %v", c.who, c.host, got, c.want)
		}
	}
}

func TestOpenSessionRunAs(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]
	control := connectAgentAs(t, w, "web-01", runAsHelloOf("app1"))

	// An administrator, an account the host offers: the agent is told which.
	code, id := openSession(t, w.clients["root"], w.srv, web, shellAs("app1"))
	if code != http.StatusCreated || !strings.HasPrefix(id, "s_") {
		t.Fatalf("admin run as app1: status = %d, id = %q, want 201", code, id)
	}
	open := readOpen(t, control)
	var params protocol.ShellParams
	if err := json.Unmarshal(open.Params, &params); err != nil {
		t.Fatal(err)
	}
	if open.SessionID != id || open.Kind != "shell" || params.RunAs != "app1" || params.Cols != 80 {
		t.Errorf("agent got %+v with %+v, want a shell as app1", open, params)
	}
	// Without run_as nothing changes, and no run_as is sent: an ordinary session.
	if code, _ := openSession(t, w.clients["root"], w.srv, web, shellRequest(80, 24)); code != http.StatusCreated {
		t.Fatalf("admin without run_as: status = %d, want 201", code)
	}
	if strings.Contains(string(readOpen(t, control).Params), "run_as") {
		t.Error("an ordinary shell was sent a run_as")
	}

	// Opening is audited with the account.
	var found bool
	for _, r := range auditRows(t, w.s.db) {
		if r.Action == "session_open" && strings.Contains(r.Detail, "kind=shell run_as=app1") {
			found = true
		}
	}
	if !found {
		t.Error("no session_open entry with run_as=app1 in the audit log")
	}
}

// Everyone who is not an administrator is refused, operators included, and the answer
// does not depend on the account being real.
func TestOpenSessionRunAsRefusesEveryoneButAdmins(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]
	connectAgentAs(t, w, "web-01", runAsHelloOf("app1"))

	for who, want := range map[string]int{
		"alice": http.StatusForbidden, // operator of the host's group
		"bob":   http.StatusForbidden, // viewer
		"carol": http.StatusNotFound,  // cannot even see the host
		"dave":  http.StatusNotFound,
	} {
		for _, account := range []string{"app1", "app2", "root"} {
			if code, _ := openSession(t, w.clients[who], w.srv, web, shellAs(account)); code != want {
				t.Errorf("%s run as %s: status = %d, want %d", who, account, code, want)
			}
		}
	}
	// No session was created for any of them, so nothing is audited as opened.
	for _, r := range auditRows(t, w.s.db) {
		if r.Action == "session_open" {
			t.Errorf("a refused run-as was audited as opened: %+v", r)
		}
	}
}

func TestOpenSessionRunAsMustBeInTheHostsCurrentHello(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]
	root := w.clients["root"]

	// Offline: nothing to ask.
	if code, _ := openSession(t, root, w.srv, web, shellAs("app1")); code != http.StatusConflict {
		t.Errorf("offline host: status = %d, want 409", code)
	}

	connectAgentAs(t, w, "web-01", runAsHelloOf("app1"))
	for _, account := range []string{
		"app2",    // a real account the host does not list
		"root",    // never
		"hn",      // the agent's own account is not a run-as
		"app1;id", // not a name at all
		"app1 ",   // nor is this the same name
		"APP1",    // names are exact
		"-u",      // or an option
	} {
		if code, _ := openSession(t, root, w.srv, web, shellAs(account)); code != http.StatusBadRequest {
			t.Errorf("run as %q: status = %d, want 400", account, code)
		}
	}

	// The list is what the open connection said last: an agent that reconnects without
	// the account (it was removed, or the agent was downgraded) loses it at once.
	connectAgentAs(t, w, "web-01", validHello())
	if code, _ := openSession(t, root, w.srv, web, shellAs("app1")); code != http.StatusBadRequest {
		t.Errorf("after the agent reconnected with no accounts: status = %d, want 400", code)
	}
}

// An agent older than 0.13.0 ignores run_as and would open the session as its own
// account. It never lists accounts, so it is never asked.
func TestOpenSessionRunAsIsNeverSentToAnOldAgent(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]
	control := connectAgentAs(t, w, "web-01", validHello()) // no user, no run_as: a 0.12.0 hello

	if code, _ := openSession(t, w.clients["root"], w.srv, web, shellAs("app1")); code != http.StatusBadRequest {
		t.Fatalf("old agent: status = %d, want 400", code)
	}
	// Nothing was sent to it: its next control message would be an open.
	if code, _ := openSession(t, w.clients["root"], w.srv, web, shellRequest(80, 24)); code != http.StatusCreated {
		t.Fatal("an ordinary shell on the old agent was refused")
	}
	if open := readOpen(t, control); strings.Contains(string(open.Params), "run_as") {
		t.Errorf("the old agent received %s", open.Params)
	}
}

func TestOpenSessionRunAsIsRefusedOnWindowsAndForOtherKinds(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]
	connectAgentAs(t, w, "web-01", runAsHelloOf("app1"))

	// Only a terminal and the file manager take one: every other kind says so instead of
	// quietly ignoring it.
	for _, kind := range []string{"tunnel", "docker"} {
		body := map[string]any{"kind": kind, "params": map[string]any{"run_as": "app1", "target": "127.0.0.1:5900"}}
		if code, _ := openSession(t, w.clients["root"], w.srv, web, body); code != http.StatusBadRequest {
			t.Errorf("run_as on a %s session: status = %d, want 400", kind, code)
		}
	}

	mustExec(t, w.s.db, `UPDATE agents SET os = 'windows' WHERE id = ?`, web)
	if code, _ := openSession(t, w.clients["root"], w.srv, web, shellAs("app1")); code != http.StatusBadRequest {
		t.Errorf("Windows host: status = %d, want 400", code)
	}
}

// What the hello says is cleaned before it is believed: only plain names, never root.
func TestHelloRunAsIsCleaned(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]
	connectAgentAs(t, w, "web-01", runAsHelloOf("root", "app1", "app1", "Bad Name", "app2;x", "app3"))

	for _, ok := range []string{"app1", "app3"} {
		if !w.s.agents.offersRunAs(web, ok) {
			t.Errorf("%s is not offered", ok)
		}
	}
	for _, bad := range []string{"root", "Bad Name", "app2;x", "", "hn"} {
		if w.s.agents.offersRunAs(web, bad) {
			t.Errorf("%q is offered", bad)
		}
	}
	var stored string
	if err := w.s.db.QueryRow(`SELECT info_json FROM agents WHERE id = ?`, web).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, "root") || strings.Contains(stored, "Bad Name") {
		t.Errorf("the stored hello keeps what was cleaned away: %s", stored)
	}
	// A Windows agent has no run-as, whatever its hello claims.
	conn := connectAgentAs(t, w, "lab-01", func() protocol.Hello { h := runAsHelloOf("app1"); h.OS = "windows"; return h }())
	_ = conn
	if w.s.agents.offersRunAs(w.hosts["lab-01"], "app1") {
		t.Error("a Windows host offers a run-as account")
	}
}

// The host list tells administrators which account the agent runs as and which it can
// act as. Nobody else gets either, even for a host they use every day.
func TestHostListShowsRunAsToAdminsOnly(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]
	connectAgentAs(t, w, "web-01", runAsHelloOf("app1", "app2"))

	var asRoot host
	if code := getJSON(t, w.clients["root"], w.srv, "/api/hosts/"+web, &asRoot); code != http.StatusOK {
		t.Fatalf("root: status = %d", code)
	}
	if asRoot.Info == nil || asRoot.Info.User != "hn" || strings.Join(asRoot.Info.RunAs, ",") != "app1,app2" {
		t.Errorf("an administrator sees %+v", asRoot.Info)
	}

	for _, who := range []string{"alice", "bob"} {
		var h host
		if code := getJSON(t, w.clients[who], w.srv, "/api/hosts/"+web, &h); code != http.StatusOK {
			t.Fatalf("%s: status = %d", who, code)
		}
		if h.Info == nil || h.Info.User != "" || len(h.Info.RunAs) != 0 || len(h.Info.RunAsDocker) != 0 {
			t.Errorf("%s sees the accounts of the host: %+v", who, h.Info)
		}
		var list []host
		getJSON(t, w.clients[who], w.srv, "/api/hosts", &list)
		for _, item := range list {
			if item.Info != nil && (item.Info.User != "" || len(item.Info.RunAs) != 0) {
				t.Errorf("%s sees the accounts in the list: %+v", who, item.Info)
			}
		}
	}
}

// A run-as session lasts only as long as its owner is an administrator (D-73): taking
// admin away ends it, while an ordinary shell of the same person, which their role in
// the group still allows, goes on.
func TestRunAsSessionEndsWhenAdminIsRemoved(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]
	control := connectAgentAs(t, w, "web-01", runAsHelloOf("app1"))

	ops := loginAs(t, w.s, w.srv, "ops", true)
	addMember(t, w.s.db, "ops", w.groups["Office"], roleOperator)

	runBrowser, runAgent := startLiveSession(t, w.srv, ops, control, web, w.secrets["web-01"], shellAs("app1"))
	plainBrowser, plainAgent := startLiveSession(t, w.srv, ops, control, web, w.secrets["web-01"], shellRequest(80, 24))

	opsID := userIDOf(t, w.s.db, "ops")
	if code := sendJSON(t, w.clients["root"], w.srv, "PATCH", "/api/users/"+itoa(opsID), map[string]any{"is_admin": false}, nil); code != http.StatusOK {
		t.Fatalf("remove admin: status = %d, want 200", code)
	}
	assertSessionClosed(t, "run-as session after admin was removed", runBrowser, runAgent)
	assertSessionAlive(t, "ordinary shell of an operator", plainBrowser, plainAgent)

	// And a new run-as is refused to them now.
	if code, _ := openSession(t, ops, w.srv, web, shellAs("app1")); code != http.StatusForbidden {
		t.Errorf("run as after losing admin: status = %d, want 403", code)
	}
}

// The close of a run-as session says which account it was.
func TestRunAsSessionCloseIsAudited(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]
	control := connectAgentAs(t, w, "web-01", runAsHelloOf("app1"))

	browser, agent := startLiveSession(t, w.srv, w.clients["root"], control, web, w.secrets["web-01"], shellAs("app1"))
	browser.Close(websocket.StatusNormalClosure, "bye")
	readError(agent) // the relay passes the close on, and the session is over

	waitFor(t, "session_close with run_as", func() bool {
		for _, r := range auditRows(t, w.s.db) {
			if r.Action == "session_close" && strings.Contains(r.Detail, "run_as=app1") {
				return true
			}
		}
		return false
	})
}

func filesAs(account string) map[string]any {
	return map[string]any{"kind": "files", "params": map[string]any{"run_as": account}}
}

// The file manager as another account: the same rules as the terminal, and the agent is
// told the account and that the session is not read-only (an administrator can write).
func TestOpenFilesSessionRunAs(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]
	control := connectAgentAs(t, w, "web-01", runAsHelloOf("app1"))

	var reply struct {
		ID       string `json:"id"`
		ReadOnly bool   `json:"readonly"`
	}
	if code := sendJSON(t, w.clients["root"], w.srv, "POST", "/api/hosts/"+web+"/sessions", filesAs("app1"), &reply); code != http.StatusCreated {
		t.Fatalf("admin files as app1: status = %d, want 201", code)
	}
	if reply.ReadOnly {
		t.Error("an administrator's run-as files session is read-only")
	}
	open := readOpen(t, control)
	var params protocol.FilesParams
	if err := json.Unmarshal(open.Params, &params); err != nil {
		t.Fatal(err)
	}
	if open.Kind != "files" || open.SessionID != reply.ID || params.RunAs != "app1" || params.ReadOnly {
		t.Errorf("agent got %+v with %+v, want a files session as app1", open, params)
	}

	// Everyone else, an operator or a viewer who may browse files, is refused; and so
	// is an account the host does not offer.
	for who, want := range map[string]int{"alice": http.StatusForbidden, "bob": http.StatusForbidden} {
		if code, _ := openSession(t, w.clients[who], w.srv, web, filesAs("app1")); code != want {
			t.Errorf("%s files as app1: status = %d, want %d", who, code, want)
		}
	}
	for _, account := range []string{"app2", "root"} {
		if code, _ := openSession(t, w.clients["root"], w.srv, web, filesAs(account)); code != http.StatusBadRequest {
			t.Errorf("files as %q: status = %d, want 400", account, code)
		}
	}
	// An ordinary files session still works for all of them, and never carries run_as.
	if code, _ := openSession(t, w.clients["bob"], w.srv, web, map[string]any{"kind": "files"}); code != http.StatusCreated {
		t.Fatalf("a viewer's ordinary files session: status = %d", code)
	}
	if strings.Contains(string(readOpen(t, control).Params), "run_as") {
		t.Error("an ordinary files session was sent a run_as")
	}
}

func TestRunAsFilesSessionEndsWhenAdminIsRemoved(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]
	control := connectAgentAs(t, w, "web-01", runAsHelloOf("app1"))

	ops := loginAs(t, w.s, w.srv, "ops", true)
	addMember(t, w.s.db, "ops", w.groups["Office"], roleOperator)
	runBrowser, runAgent := startLiveSession(t, w.srv, ops, control, web, w.secrets["web-01"], filesAs("app1"))
	plainBrowser, plainAgent := startLiveSession(t, w.srv, ops, control, web, w.secrets["web-01"], map[string]any{"kind": "files"})

	if code := sendJSON(t, w.clients["root"], w.srv, "PATCH", "/api/users/"+itoa(userIDOf(t, w.s.db, "ops")), map[string]any{"is_admin": false}, nil); code != http.StatusOK {
		t.Fatalf("remove admin: status = %d", code)
	}
	assertSessionClosed(t, "run-as files session after admin was removed", runBrowser, runAgent)
	assertSessionAlive(t, "ordinary files session of an operator", plainBrowser, plainAgent)
}

// The audit line of a change made as another account says so, and gets it from the
// session record, not from what the agent reported.
func TestFileChangeAuditCarriesRunAs(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]
	control := connectAgentAs(t, w, "web-01", runAsHelloOf("app1"))

	code, id := openSession(t, w.clients["root"], w.srv, web, filesAs("app1"))
	if code != http.StatusCreated {
		t.Fatalf("open: status = %d", code)
	}
	readOpen(t, control)
	_, plain := openSession(t, w.clients["root"], w.srv, web, map[string]any{"kind": "files"})
	readOpen(t, control)

	sendMessage(t, control, protocol.TypeFileChange, protocol.FileChange{SessionID: id, Op: "mkdir", Path: "/srv/app1/new", OK: true})
	sendMessage(t, control, protocol.TypeFileChange, protocol.FileChange{SessionID: id, Op: "delete", Path: "/srv/app1/old", OK: false, Error: "permission denied"})
	sendMessage(t, control, protocol.TypeFileChange, protocol.FileChange{SessionID: plain, Op: "mkdir", Path: "/home/hn/new", OK: true})

	waitFor(t, "three file audit lines", func() bool {
		n := 0
		for _, r := range auditRows(t, w.s.db) {
			if strings.HasPrefix(r.Action, "file_") {
				n++
			}
		}
		return n == 3
	})
	var asApp, asAgent int
	for _, r := range auditRows(t, w.s.db) {
		if !strings.HasPrefix(r.Action, "file_") {
			continue
		}
		switch {
		case strings.Contains(r.Detail, "run_as=app1"):
			asApp++
			if !strings.Contains(r.Detail, "/srv/app1/") {
				t.Errorf("the run_as line is about another path: %s", r.Detail)
			}
		default:
			asAgent++
			if strings.Contains(r.Detail, "run_as") {
				t.Errorf("an ordinary change carries run_as: %s", r.Detail)
			}
		}
	}
	if asApp != 2 || asAgent != 1 {
		t.Errorf("%d lines as app1 and %d as the agent, want 2 and 1", asApp, asAgent)
	}
	// A failed one keeps its FAILED text, and the account comes after it.
	var failed string
	for _, r := range auditRows(t, w.s.db) {
		if r.Action == "file_delete" {
			failed = r.Detail
		}
	}
	if !strings.Contains(failed, "FAILED: permission denied") || !strings.HasSuffix(failed, " run_as=app1") {
		t.Errorf("failed delete audited as %q", failed)
	}
}

// The owner of an ended files session is remembered with the account it ran as, so a
// report that arrives a moment late is still audited as that account (D-37, D-73).
func TestChangeOwnerRemembersTheAccountAfterTheSessionEnds(t *testing.T) {
	table := newSessionTable(time.Minute)
	sess, err := table.create(7, "agent-a", protocol.KindFiles, actionRunAs, "app1", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, runAs, ok := table.changeOwner(sess.id, protocol.KindFiles); !ok || runAs != "app1" {
		t.Errorf("while running: runAs = %q, ok = %v", runAs, ok)
	}
	table.end(sess)
	if user, agent, runAs, ok := table.changeOwner(sess.id, protocol.KindFiles); !ok || user != 7 || agent != "agent-a" || runAs != "app1" {
		t.Errorf("after it ended: %d %q %q %v", user, agent, runAs, ok)
	}
}
