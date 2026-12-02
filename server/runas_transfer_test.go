package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/coder/websocket"

	"headnode/protocol"
)

// Tests for run-as in a download, a pull and a file send (M13 Part 3, D-73).

// getAs asks for a download as the given account, in the background (the request waits
// for the agent, and the test is the agent).
func getAs(client *http.Client, srvURL, hostID, path, runAs string) <-chan getResult {
	done := make(chan getResult, 1)
	go func() {
		query := "path=" + url.QueryEscape(path)
		if runAs != "" {
			query += "&run_as=" + url.QueryEscape(runAs)
		}
		resp, err := client.Get(srvURL + "/api/hosts/" + hostID + "/download?" + query)
		done <- getResult{resp, err}
	}()
	return done
}

func TestDownloadRunAs(t *testing.T) {
	w := newPermWorld(t)
	web, secret := w.hosts["web-01"], w.secrets["web-01"]
	control := connectAgentAs(t, w, "web-01", runAsHelloOf("app1"))

	pending := getAs(w.clients["root"], w.srv.URL, web, "/home/app1/.env", "app1")
	open := readOpen(t, control)
	var params protocol.DownloadParams
	if err := json.Unmarshal(open.Params, &params); err != nil {
		t.Fatal(err)
	}
	if open.Kind != protocol.KindDownload || params.Path != "/home/app1/.env" || params.RunAs != "app1" {
		t.Fatalf("the agent was asked for %+v with %+v, want a download as app1", open, params)
	}
	agent := dialAgentOf(t, w.srv.URL, web, secret, open.SessionID)
	sendHeader(t, agent, ".env", 7)
	writeFrame(t, agent, websocket.MessageBinary, "SECRET=")
	agent.Close(websocket.StatusNormalClosure, "")

	resp := waitResult(t, pending)
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(body) != "SECRET=" {
		t.Fatalf("download: status %d, body %q", resp.StatusCode, body)
	}
	var found bool
	for _, r := range auditRows(t, w.s.db) {
		if r.Action == "file_download" && strings.Contains(r.Detail, "path=/home/app1/.env") && strings.HasSuffix(r.Detail, " run_as=app1") {
			found = true
		}
	}
	if !found {
		t.Error("the download is not audited with run_as=app1")
	}
}

// Nobody but an administrator, and no account the host does not offer, gets as far as
// asking the agent: it is told nothing.
func TestDownloadRunAsRefusals(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]
	control := connectAgentAs(t, w, "web-01", runAsHelloOf("app1"))

	for _, c := range []struct {
		who, account string
		want         int
	}{
		{"alice", "app1", http.StatusForbidden}, // an operator, who may download as herself
		{"bob", "app1", http.StatusForbidden},
		{"carol", "app1", http.StatusNotFound},
		{"root", "app2", http.StatusBadRequest},
		{"root", "root", http.StatusBadRequest},
	} {
		res := <-getAs(w.clients[c.who], w.srv.URL, web, "/home/app1/.env", c.account)
		if res.err != nil {
			t.Fatal(res.err)
		}
		res.resp.Body.Close()
		if res.resp.StatusCode != c.want {
			t.Errorf("%s as %s: status = %d, want %d", c.who, c.account, res.resp.StatusCode, c.want)
		}
	}
	// None of them reached the agent: the next thing it is asked is this ordinary session.
	if code, _ := openSession(t, w.clients["root"], w.srv, web, shellRequest(80, 24)); code != http.StatusCreated {
		t.Fatal("could not open an ordinary shell")
	}
	if open := readOpen(t, control); open.Kind != "shell" {
		t.Errorf("the agent was sent a %s session first", open.Kind)
	}
}

func TestPullRunAs(t *testing.T) {
	w := newPermWorld(t)
	web, secret := w.hosts["web-01"], w.secrets["web-01"]
	control := connectAgentAs(t, w, "web-01", runAsHelloOf("app1"))
	pull := func(who, account string) <-chan int {
		body := map[string]any{"path": "/home/app1/app.tar", "run_as": account}
		done := make(chan int, 1)
		go func() { done <- sendJSON(t, w.clients[who], w.srv, "POST", "/api/hosts/"+web+"/pull", body, nil) }()
		return done
	}

	for _, who := range []string{"alice", "bob"} {
		if code := <-pull(who, "app1"); code != http.StatusForbidden {
			t.Errorf("%s pulling as app1: status = %d, want 403", who, code)
		}
	}
	if code := <-pull("root", "app2"); code != http.StatusBadRequest {
		t.Errorf("pulling as an account the host does not offer: status = %d, want 400", code)
	}

	done := pull("root", "app1")
	open := readOpen(t, control)
	var params protocol.DownloadParams
	json.Unmarshal(open.Params, &params)
	if params.RunAs != "app1" || params.Path != "/home/app1/app.tar" {
		t.Fatalf("the agent was asked %+v", params)
	}
	agent := dialAgentOf(t, w.srv.URL, web, secret, open.SessionID)
	sendHeader(t, agent, "app.tar", 4)
	writeFrame(t, agent, websocket.MessageBinary, "data")
	agent.Close(websocket.StatusNormalClosure, "")
	if code := <-done; code != http.StatusCreated {
		t.Fatalf("pull: status = %d, want 201", code)
	}
	var found bool
	for _, r := range auditRows(t, w.s.db) {
		if r.Action == "file_upload" && strings.HasSuffix(r.Detail, " run_as=app1") {
			found = true
		}
	}
	if !found {
		t.Error("the pull is not audited with run_as=app1")
	}
}

func TestRunAsDownloadEndsWhenAdminIsRemoved(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]
	control := connectAgentAs(t, w, "web-01", runAsHelloOf("app1"))
	ops := loginAs(t, w.s, w.srv, "ops", true)

	pending := getAs(ops, w.srv.URL, web, "/home/app1/big", "app1")
	open := readOpen(t, control)
	agent := dialAgentOf(t, w.srv.URL, web, w.secrets["web-01"], open.SessionID)
	sendHeader(t, agent, "big", 100000)
	writeFrame(t, agent, websocket.MessageBinary, strings.Repeat("x", 8192)) // enough for the response to start
	resp := waitResult(t, pending)                                           // the body is being streamed

	if code := sendJSON(t, w.clients["root"], w.srv, "PATCH", "/api/users/"+itoa(userIDOf(t, w.s.db, "ops")), map[string]any{"is_admin": false}, nil); code != http.StatusOK {
		t.Fatalf("remove admin: status = %d", code)
	}
	if err := readError(agent); err == nil {
		t.Error("the agent's side of the download is still open")
	}
	resp.Body.Close()
}

// ------------------------------------------------------------------ transfers

func startRunAsTransfer(t *testing.T, w *permWorld, who, fileID, runAs string, hosts ...string) (int, transferView) {
	t.Helper()
	body := map[string]any{"file_id": fileID, "agent_ids": hosts, "dest_path": "/srv/app1/app.bin", "mode": "0640"}
	if runAs != "" {
		body["run_as"] = runAs
	}
	var view transferView
	code := sendJSON(t, w.clients[who], w.srv, "POST", "/api/transfers", body, &view)
	return code, view
}

func TestTransferRunAsGoesOnlyToHostsThatOfferTheAccount(t *testing.T) {
	w := newPermWorld(t)
	office := w.groups["Office"]
	web1 := w.hosts["web-01"]
	web2, web2Secret := addHostWithSecret(t, w.s.db, "web-02", office)
	web3, web3Secret := addHostWithSecret(t, w.s.db, "web-03", office)
	win, winSecret := addHostWithSecret(t, w.s.db, "win-01", office)
	offline, _ := addHostWithSecret(t, w.s.db, "off-01", office)

	control1 := connectAgentAs(t, w, "web-01", runAsHelloOf("app1", "app2"))
	connectHost := func(id, secret string, hello protocol.Hello) *websocket.Conn {
		conn, _, err := dialAgent(w.srv, id, secret)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.CloseNow() })
		sendMessage(t, conn, protocol.TypeHello, hello)
		waitFor(t, "agent to be online", func() bool { online, _ := w.s.agents.status(id); return online })
		return conn
	}
	connectHost(web2, web2Secret, runAsHelloOf("app2")) // offers app2 only
	connectHost(web3, web3Secret, validHello())         // an agent older than 0.13.0: no accounts at all
	winHello := runAsHelloOf("app1")
	winHello.OS = "windows"
	connectHost(win, winSecret, winHello)
	mustExec(t, w.s.db, `UPDATE agents SET os = 'windows' WHERE id = ?`, win)

	_, file := upload(t, w.clients["root"], w.srv, "file", "app.bin", "data")
	code, started := startRunAsTransfer(t, w, "root", file.ID, "app1", web1, web2, web3, win, offline)
	if code != http.StatusCreated {
		t.Fatalf("start: status = %d, want 201", code)
	}
	if started.RunAs != "app1" {
		t.Errorf("view run_as = %q", started.RunAs)
	}
	status := map[string]transferHostView{}
	for _, h := range started.Hosts {
		status[h.AgentID] = h
	}
	// The host that offers it is told, with the account. The others fail on their own,
	// each with its reason, and the one that offers it still goes ahead.
	if status[web1].Status != "pending" {
		t.Errorf("web-01: %+v, want pending", status[web1])
	}
	fetch := readFetch(t, control1)
	if fetch.RunAs != "app1" || fetch.DestPath != "/srv/app1/app.bin" {
		t.Errorf("web-01 was sent %+v", fetch)
	}
	for _, c := range []struct {
		id, want string
	}{
		{web2, `does not offer the account "app1"`},
		{web3, `does not offer the account "app1"`},
		{win, "only supported on Linux"},
		{offline, "host offline"},
	} {
		if h := status[c.id]; h.Status != "error" || !strings.Contains(h.Error, c.want) {
			t.Errorf("%s: %+v, want an error saying %q", c.id, h, c.want)
		}
	}

	// Audit: the start and the result both carry the account.
	reportResult(t, control1, started.ID, true, "")
	waitFor(t, "the start and the result in the audit log", func() bool {
		var start, result bool
		for _, r := range auditRows(t, w.s.db) {
			if r.Action == "transfer_start" && strings.HasSuffix(r.Detail, " run_as=app1") {
				start = true
			}
			if r.Action == "transfer_result" && strings.HasSuffix(r.Detail, " run_as=app1") {
				result = true
			}
		}
		return start && result
	})
}

func TestTransferRunAsIsForAdminsOnly(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]
	control := connectAgentAs(t, w, "web-01", runAsHelloOf("app1"))
	_, file := upload(t, w.clients["alice"], w.srv, "file", "app.bin", "data")

	// An operator may send a file to the host as herself, and not as an app account.
	if code, _ := startRunAsTransfer(t, w, "alice", file.ID, "app1", web); code != http.StatusForbidden {
		t.Errorf("operator: status = %d, want 403", code)
	}
	if code, _ := startRunAsTransfer(t, w, "alice", file.ID, "", web); code != http.StatusCreated {
		t.Fatalf("the same transfer as herself: status = %d, want 201", code)
	}
	if fetch := readFetch(t, control); fetch.RunAs != "" {
		t.Errorf("an ordinary transfer was sent run_as %q", fetch.RunAs)
	}
	// Nothing was started by the refused one.
	for _, r := range auditRows(t, w.s.db) {
		if r.Action == "transfer_start" && strings.Contains(r.Detail, "run_as") {
			t.Errorf("a refused transfer was audited as started: %+v", r)
		}
	}
}
