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

func TestProfileLinks(t *testing.T) {
	w := newPermWorld(t)
	alice := w.clients["alice"]

	var me struct {
		InfraURL     string `json:"infra_url"`
		OrchestraURL string `json:"orchestra_url"`
	}
	if code := getJSON(t, alice, w.srv, "/api/me", &me); code != http.StatusOK || me.InfraURL != "" || me.OrchestraURL != "" {
		t.Fatalf("a new account: status %d, %+v, want no links", code, me)
	}

	// Both fields are needed, so a form that sends one cannot erase the other.
	if code := sendJSON(t, alice, w.srv, "PUT", "/api/me/links", map[string]any{"infra_url": "https://infra.example.com"}, nil); code != http.StatusBadRequest {
		t.Errorf("one field only: status = %d, want 400", code)
	}
	if code := sendJSON(t, alice, w.srv, "PUT", "/api/me/links", map[string]any{"infra_url": "javascript:alert(1)", "orchestra_url": ""}, nil); code != http.StatusBadRequest {
		t.Errorf("javascript: address: status = %d, want 400", code)
	}

	body := map[string]any{"infra_url": "https://infra.example.com/", "orchestra_url": ""}
	if code := sendJSON(t, alice, w.srv, "PUT", "/api/me/links", body, &me); code != http.StatusOK || me.InfraURL != "https://infra.example.com" {
		t.Fatalf("saving: status %d, %+v", code, me)
	}
	if code := getJSON(t, alice, w.srv, "/api/me", &me); code != http.StatusOK || me.InfraURL != "https://infra.example.com" || me.OrchestraURL != "" {
		t.Errorf("after saving: status %d, %+v", code, me)
	}
	if !hasAudit(t, w.s, "profile_links") {
		t.Error("no profile_links line in the audit log")
	}

	// They are a person's own: bob has none.
	if code := getJSON(t, w.clients["bob"], w.srv, "/api/me", &me); code != http.StatusOK || me.InfraURL != "" {
		t.Errorf("another user: status %d, %+v, want no links", code, me)
	}

	// An empty text hides the link again.
	body = map[string]any{"infra_url": "", "orchestra_url": ""}
	if code := sendJSON(t, alice, w.srv, "PUT", "/api/me/links", body, &me); code != http.StatusOK || me.InfraURL != "" {
		t.Errorf("clearing: status %d, %+v", code, me)
	}
}
