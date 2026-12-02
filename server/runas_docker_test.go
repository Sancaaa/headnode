package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"headnode/protocol"
)

// Tests for the Docker tab as another account (D-75).

func dockerAs(account string) map[string]any {
	return map[string]any{"kind": "docker", "params": map[string]any{"run_as": account}}
}

func TestOpenDockerSessionRunAs(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]
	control := connectAgentAs(t, w, "web-01", runAsHelloOf("app1"))

	code, id := openSession(t, w.clients["root"], w.srv, web, dockerAs("app1"))
	if code != http.StatusCreated {
		t.Fatalf("admin docker as app1: status = %d, want 201", code)
	}
	open := readOpen(t, control)
	var params protocol.DockerParams
	if err := json.Unmarshal(open.Params, &params); err != nil {
		t.Fatal(err)
	}
	if open.Kind != "docker" || open.SessionID != id || params.RunAs != "app1" {
		t.Errorf("agent got %+v with %+v, want a docker session as app1", open, params)
	}

	// The rules are the terminal's: an administrator only (an operator may use Docker as
	// herself and not as an app account), and an account the host offers.
	for who, want := range map[string]int{"alice": http.StatusForbidden, "bob": http.StatusForbidden} {
		if code, _ := openSession(t, w.clients[who], w.srv, web, dockerAs("app1")); code != want {
			t.Errorf("%s docker as app1: status = %d, want %d", who, code, want)
		}
	}
	for _, account := range []string{"app2", "root"} {
		if code, _ := openSession(t, w.clients["root"], w.srv, web, dockerAs(account)); code != http.StatusBadRequest {
			t.Errorf("docker as %q: status = %d, want 400", account, code)
		}
	}

	// An ordinary Docker session is exactly what it was: params with nothing in them.
	if code, _ := openSession(t, w.clients["alice"], w.srv, web, map[string]any{"kind": "docker"}); code != http.StatusCreated {
		t.Fatalf("an operator's ordinary docker session: status = %d", code)
	}
	if got := strings.TrimSpace(string(readOpen(t, control).Params)); got != "{}" {
		t.Errorf("an ordinary docker session was sent %s, want {}", got)
	}
}

// The audit line of a change made through a docker session as another account says so,
// and gets the account from the session record.
func TestDockerChangeAuditCarriesRunAs(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]
	control := connectAgentAs(t, w, "web-01", runAsHelloOf("app1"))

	_, asApp := openSession(t, w.clients["root"], w.srv, web, dockerAs("app1"))
	readOpen(t, control)
	_, plain := openSession(t, w.clients["root"], w.srv, web, map[string]any{"kind": "docker"})
	readOpen(t, control)

	sendMessage(t, control, protocol.TypeDockerChange, protocol.DockerChange{SessionID: asApp, Op: "restart", Command: "docker compose -p shop restart", OK: true})
	sendMessage(t, control, protocol.TypeDockerChange, protocol.DockerChange{SessionID: plain, Op: "stop", Command: "docker stop web", OK: true})

	waitFor(t, "two docker audit lines", func() bool {
		n := 0
		for _, r := range auditRows(t, w.s.db) {
			if strings.HasPrefix(r.Action, "docker_") {
				n++
			}
		}
		return n == 2
	})
	for _, r := range auditRows(t, w.s.db) {
		switch r.Action {
		case "docker_restart":
			if !strings.HasSuffix(r.Detail, " run_as=app1") {
				t.Errorf("the change as app1 is audited as %q", r.Detail)
			}
		case "docker_stop":
			if strings.Contains(r.Detail, "run_as") {
				t.Errorf("the ordinary change carries run_as: %q", r.Detail)
			}
		}
	}
}

func TestRunAsDockerSessionEndsWhenAdminIsRemoved(t *testing.T) {
	w := newPermWorld(t)
	web := w.hosts["web-01"]
	control := connectAgentAs(t, w, "web-01", runAsHelloOf("app1"))

	ops := loginAs(t, w.s, w.srv, "ops", true)
	addMember(t, w.s.db, "ops", w.groups["Office"], roleOperator)
	runBrowser, runAgent := startLiveSession(t, w.srv, ops, control, web, w.secrets["web-01"], dockerAs("app1"))
	plainBrowser, plainAgent := startLiveSession(t, w.srv, ops, control, web, w.secrets["web-01"], map[string]any{"kind": "docker"})

	if code := sendJSON(t, w.clients["root"], w.srv, "PATCH", "/api/users/"+itoa(userIDOf(t, w.s.db, "ops")), map[string]any{"is_admin": false}, nil); code != http.StatusOK {
		t.Fatalf("remove admin: status = %d", code)
	}
	assertSessionClosed(t, "run-as docker session after admin was removed", runBrowser, runAgent)
	assertSessionAlive(t, "ordinary docker session of an operator", plainBrowser, plainAgent)
}
