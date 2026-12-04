package server

import (
	"net/http"
	"strings"
	"testing"
)

func TestCleanDashboardURL(t *testing.T) {
	good := [][2]string{ // input, what is kept
		{"https://infra.example.com", "https://infra.example.com"},
		{"  https://infra.example.com/  ", "https://infra.example.com"},
		{"https://infra.example.com:8443/x", "https://infra.example.com:8443/x"},
		{"", ""}, // hides the link
	}
	for _, c := range good {
		if got, ok := cleanDashboardURL(c[0]); !ok || got != c[1] {
			t.Errorf("%q: got %q, %v, want %q", c[0], got, ok, c[1])
		}
	}
	// A javascript: address in an href would run in headnode's page, and plain http would send
	// the person to an address that others can read and change on the way.
	bad := []string{
		"javascript:alert(1)", "http://infra.example.com", "ftp://x.example.com", "//infra.example.com",
		"https://", "https://user:pw@infra.example.com", "https://infra.example.com/?a=1", "https://infra.example.com/#x",
		"https://infra example.com", "https://" + strings.Repeat("a", 2100) + ".com",
	}
	for _, in := range bad {
		if got, ok := cleanDashboardURL(in); ok {
			t.Errorf("%q was accepted as %q", in, got)
		}
	}
}

func TestDashboardLinks(t *testing.T) {
	w := newPermWorld(t)
	root, alice, bob := w.clients["root"], w.clients["alice"], w.clients["bob"]

	var me struct {
		InfraURL     string `json:"infra_url"`
		OrchestraURL string `json:"orchestra_url"`
		FactoryURL   string `json:"factory_url"`
	}
	if code := getJSON(t, alice, w.srv, "/api/me", &me); code != http.StatusOK || me.InfraURL != "" || me.OrchestraURL != "" || me.FactoryURL != "" {
		t.Fatalf("a new database: status %d, %+v, want no links", code, me)
	}

	// Only an administrator changes them.
	body := map[string]any{"infra_url": "https://infra.example.com", "orchestra_url": "", "factory_url": ""}
	if code := sendJSON(t, alice, w.srv, "PUT", "/api/settings/links", body, nil); code != http.StatusForbidden {
		t.Errorf("alice saving: status = %d, want 403", code)
	}

	// All three fields are needed, so a form that sends fewer cannot erase the others.
	if code := sendJSON(t, root, w.srv, "PUT", "/api/settings/links", map[string]any{"infra_url": "https://infra.example.com"}, nil); code != http.StatusBadRequest {
		t.Errorf("one field only: status = %d, want 400", code)
	}
	// A body from before factory_url existed is refused too, and erases nothing.
	if code := sendJSON(t, root, w.srv, "PUT", "/api/settings/links", map[string]any{"infra_url": "https://infra.example.com", "orchestra_url": "https://orchestra.example.com"}, nil); code != http.StatusBadRequest {
		t.Errorf("no factory_url: status = %d, want 400", code)
	}
	if code := sendJSON(t, root, w.srv, "PUT", "/api/settings/links", map[string]any{"infra_url": "javascript:alert(1)", "orchestra_url": "", "factory_url": ""}, nil); code != http.StatusBadRequest {
		t.Errorf("javascript: address: status = %d, want 400", code)
	}
	// factory_url follows the same rule: plain http is refused.
	if code := sendJSON(t, root, w.srv, "PUT", "/api/settings/links", map[string]any{"infra_url": "", "orchestra_url": "", "factory_url": "http://factory.example.com"}, nil); code != http.StatusBadRequest {
		t.Errorf("http factory_url: status = %d, want 400", code)
	}
	// A refused request changes nothing.
	if code := getJSON(t, alice, w.srv, "/api/me", &me); code != http.StatusOK || me.InfraURL != "" || me.OrchestraURL != "" || me.FactoryURL != "" {
		t.Errorf("after refused requests: status %d, %+v, want no links", code, me)
	}

	body = map[string]any{"infra_url": "https://infra.example.com/", "orchestra_url": "https://orchestra.example.com", "factory_url": "https://factory.example.com/"}
	if code := sendJSON(t, root, w.srv, "PUT", "/api/settings/links", body, &me); code != http.StatusOK || me.InfraURL != "https://infra.example.com" || me.FactoryURL != "https://factory.example.com" {
		t.Fatalf("saving: status %d, %+v", code, me)
	}
	if !hasAudit(t, w.s, "dashboard_links") {
		t.Error("no dashboard_links line in the audit log")
	}

	// They are the same for everybody: every user's /api/me carries them.
	for name, c := range map[string]*http.Client{"alice": alice, "bob": bob} {
		if code := getJSON(t, c, w.srv, "/api/me", &me); code != http.StatusOK || me.InfraURL != "https://infra.example.com" || me.OrchestraURL != "https://orchestra.example.com" || me.FactoryURL != "https://factory.example.com" {
			t.Errorf("%s after saving: status %d, %+v", name, code, me)
		}
	}

	// An empty text hides one link and keeps the other.
	body = map[string]any{"infra_url": "", "orchestra_url": "https://orchestra.example.com", "factory_url": "https://factory.example.com"}
	if code := sendJSON(t, root, w.srv, "PUT", "/api/settings/links", body, &me); code != http.StatusOK || me.InfraURL != "" {
		t.Errorf("clearing one: status %d, %+v", code, me)
	}
	if code := getJSON(t, bob, w.srv, "/api/me", &me); code != http.StatusOK || me.InfraURL != "" || me.OrchestraURL != "https://orchestra.example.com" || me.FactoryURL != "https://factory.example.com" {
		t.Errorf("after clearing one: status %d, %+v", code, me)
	}
}
