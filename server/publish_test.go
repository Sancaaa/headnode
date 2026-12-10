package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// ------------------------------------------------------------- helpers

// publish publishes an upload as the given client.
func publish(t *testing.T, w *permWorld, who, fileID, expiresIn, note string) (int, publishView) {
	t.Helper()
	var view publishView
	code := sendJSON(t, w.clients[who], w.srv, "POST", "/api/publishes",
		map[string]any{"file_id": fileID, "expires_in": expiresIn, "note": note}, &view)
	return code, view
}

// uploaded uploads a file as who and fails the test if that does not work.
func uploaded(t *testing.T, w *permWorld, who, name, content string) uploadReply {
	t.Helper()
	code, reply := upload(t, w.clients[who], w.srv, "file", name, content)
	if code != http.StatusCreated {
		t.Fatalf("%s uploading %s: status = %d, want 201", who, name, code)
	}
	return reply
}

// publicGet fetches a path like a fresh host would: no cookie, no Origin.
func publicGet(t *testing.T, srv *httptest.Server, path string, header map[string]string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest("GET", srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp, string(body)
}

func listPublishes(t *testing.T, w *permWorld, who string) []publishView {
	t.Helper()
	var list []publishView
	if code := getJSON(t, w.clients[who], w.srv, "/api/publishes", &list); code != http.StatusOK {
		t.Fatalf("%s listing publishes: status = %d, want 200", who, code)
	}
	return list
}

// ------------------------------------------------------------- tests

func TestPublishNeedsTheRightToUpload(t *testing.T) {
	w := newPermWorld(t)
	file := uploaded(t, w, "alice", "tool", "data")

	// A viewer and someone in no group may not touch publishes at all.
	for _, who := range []string{"bob", "carol", "dave"} {
		if code := getJSON(t, w.clients[who], w.srv, "/api/publishes", nil); code != http.StatusForbidden {
			t.Errorf("%s listing: status = %d, want 403", who, code)
		}
		if code, _ := publish(t, w, who, file.ID, "never", ""); code != http.StatusForbidden {
			t.Errorf("%s publishing: status = %d, want 403", who, code)
		}
		if code := getJSON(t, w.clients[who], w.srv, "/api/files/mine", nil); code != http.StatusForbidden {
			t.Errorf("%s listing own uploads: status = %d, want 403", who, code)
		}
	}
	// No login at all.
	anon := &http.Client{Jar: emptyJar(t)}
	if code := getJSON(t, anon, w.srv, "/api/publishes", nil); code != http.StatusUnauthorized {
		t.Errorf("no login: status = %d, want 401", code)
	}
	// A change from another site is refused even with a valid cookie.
	req, _ := http.NewRequest("POST", w.srv.URL+"/api/publishes", strings.NewReader(`{"file_id":"`+file.ID+`"}`))
	req.Header.Set("Origin", "http://evil.example")
	req.Header.Set("Content-Type", "application/json")
	resp, err := w.clients["alice"].Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("foreign Origin: status = %d, want 403", resp.StatusCode)
	}
	if n := count(t, w.s.db, `SELECT COUNT(*) FROM published_files`); n != 0 {
		t.Errorf("%d publishes exist, want none", n)
	}
}

func TestPublishServesTheFileWithoutALogin(t *testing.T) {
	w := newPermWorld(t)
	content := "#!/bin/sh\necho bootstrap\n"
	file := uploaded(t, w, "alice", "boot strap.sh", content)

	code, p := publish(t, w, "alice", file.ID, "24h", "  infra bootstrap  ")
	if code != http.StatusCreated {
		t.Fatalf("publish: status = %d, want 201", code)
	}
	if len(p.Token) != 64 || p.Status != "active" || p.Note != "infra bootstrap" || p.SHA256 != file.SHA256 ||
		p.Size != int64(len(content)) || p.Downloads != 0 || p.ExpiresAt == nil || p.RevokedAt != nil {
		t.Errorf("publish = %+v", p)
	}
	if want := w.srv.URL + "/pub/" + p.Token + "/boot%20strap.sh"; p.URL != want {
		t.Errorf("url = %q, want %q", p.URL, want)
	}
	if left := time.Until(*p.ExpiresAt); left < 23*time.Hour || left > 24*time.Hour+time.Minute {
		t.Errorf("expires in %v, want about 24h", left)
	}

	// Both forms of the URL serve the exact bytes, with the headers that keep a
	// browser from treating it as a page.
	for _, path := range []string{"/pub/" + p.Token + "/boot%20strap.sh", "/pub/" + p.Token} {
		resp, body := publicGet(t, w.srv, path, nil)
		if resp.StatusCode != http.StatusOK || body != content {
			t.Fatalf("GET %s: status = %d, body = %q", path, resp.StatusCode, body)
		}
		if got := resp.Header.Get("Content-Type"); got != "application/octet-stream" {
			t.Errorf("Content-Type = %q", got)
		}
		if got := resp.Header.Get("Content-Disposition"); !strings.HasPrefix(got, "attachment;") || !strings.Contains(got, "boot strap.sh") {
			t.Errorf("Content-Disposition = %q", got)
		}
		if resp.Header.Get("X-Content-Type-Options") != "nosniff" || resp.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("headers = %v", resp.Header)
		}
	}

	// Range works, so an interrupted download can resume.
	resp, body := publicGet(t, w.srv, "/pub/"+p.Token, map[string]string{"Range": "bytes=3-7"})
	if resp.StatusCode != http.StatusPartialContent || body != content[3:8] {
		t.Errorf("range: status = %d, body = %q, want 206 and %q", resp.StatusCode, body, content[3:8])
	}

	// Three downloads counted. A HEAD request is not one.
	req, _ := http.NewRequest("HEAD", w.srv.URL+"/pub/"+p.Token, nil)
	headResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	headResp.Body.Close()
	if headResp.StatusCode != http.StatusOK {
		t.Errorf("HEAD: status = %d, want 200", headResp.StatusCode)
	}
	list := listPublishes(t, w, "alice")
	if len(list) != 1 || list[0].Downloads != 3 || list[0].ID != p.ID {
		t.Errorf("list = %+v, want one publish with 3 downloads", list)
	}

	// The audit log says who published what, and never holds the token.
	var found bool
	for _, r := range auditRows(t, w.s.db) {
		if strings.Contains(r.Detail, p.Token) {
			t.Errorf("the audit log holds the token: %q", r.Detail)
		}
		if r.Action == "file_publish" && strings.Contains(r.Detail, "file=boot strap.sh") && strings.Contains(r.Detail, "expires=24h") {
			found = true
		}
	}
	if !found {
		t.Error("no file_publish entry in the audit log")
	}
}

func TestPublishWithoutExpiryNeverExpires(t *testing.T) {
	w := newPermWorld(t)
	file := uploaded(t, w, "alice", "tool", "data")
	// No expires_in at all means never.
	var p publishView
	if code := sendJSON(t, w.clients["alice"], w.srv, "POST", "/api/publishes", map[string]any{"file_id": file.ID}, &p); code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", code)
	}
	if p.ExpiresAt != nil || p.Status != "active" {
		t.Errorf("publish = %+v, want no expiry", p)
	}
}

func TestPublishValidatesTheRequest(t *testing.T) {
	w := newPermWorld(t)
	file := uploaded(t, w, "alice", "tool", "data")

	cases := []struct {
		name      string
		fileID    string
		expiresIn string
		note      string
		want      int
	}{
		{"unknown lifetime", file.ID, "2h", "", http.StatusBadRequest},
		{"note too long", file.ID, "1h", strings.Repeat("a", 101), http.StatusBadRequest},
		{"control character in the note", file.ID, "1h", "a\nb", http.StatusBadRequest},
		{"unknown file", "f_nope", "1h", "", http.StatusNotFound},
		{"no file", "", "1h", "", http.StatusNotFound},
		{"note of exactly 100", file.ID, "1h", strings.Repeat("é", 100), http.StatusCreated},
	}
	for _, c := range cases {
		if code, _ := publish(t, w, "alice", c.fileID, c.expiresIn, c.note); code != c.want {
			t.Errorf("%s: status = %d, want %d", c.name, code, c.want)
		}
	}
}

func TestOperatorsOnlySeeAndUseTheirOwnUploadsAndPublishes(t *testing.T) {
	w := newPermWorld(t)
	// A second operator, in another group.
	addMember(t, w.s.db, "dave", w.groups["Lab"], roleOperator)

	aliceFile := uploaded(t, w, "alice", "alice.bin", "alice's bytes")
	daveFile := uploaded(t, w, "dave", "dave.bin", "dave's bytes")
	rootFile := uploaded(t, w, "root", "root.bin", "root's bytes")

	// "Mine" holds only the caller's uploads. An admin gets all.
	names := func(who string) string {
		var files []fileView
		if code := getJSON(t, w.clients[who], w.srv, "/api/files/mine", &files); code != http.StatusOK {
			t.Fatalf("%s: /api/files/mine status = %d", who, code)
		}
		var out []string
		for _, f := range files {
			out = append(out, f.Name)
		}
		return strings.Join(out, ",")
	}
	if got := names("alice"); got != "alice.bin" {
		t.Errorf("alice's uploads = %q, want alice.bin", got)
	}
	if got := names("dave"); got != "dave.bin" {
		t.Errorf("dave's uploads = %q, want dave.bin", got)
	}
	if got := names("root"); got != "root.bin,dave.bin,alice.bin" {
		t.Errorf("root's uploads = %q, want all three, newest first", got)
	}
	// The list of every upload stays for admins.
	if code := getJSON(t, w.clients["alice"], w.srv, "/api/files", nil); code != http.StatusForbidden {
		t.Errorf("operator GET /api/files: status = %d, want 403", code)
	}

	// Someone else's upload is "not found", for an operator.
	if code, _ := publish(t, w, "alice", daveFile.ID, "1h", ""); code != http.StatusNotFound {
		t.Errorf("alice publishing dave's upload: status = %d, want 404", code)
	}
	if code, _ := publish(t, w, "alice", rootFile.ID, "1h", ""); code != http.StatusNotFound {
		t.Errorf("alice publishing root's upload: status = %d, want 404", code)
	}
	// An admin may publish anyone's.
	code, rootPub := publish(t, w, "root", aliceFile.ID, "1h", "")
	if code != http.StatusCreated {
		t.Fatalf("root publishing alice's upload: status = %d, want 201", code)
	}
	_, alicePub := publish(t, w, "alice", aliceFile.ID, "1h", "")
	_, davePub := publish(t, w, "dave", daveFile.ID, "1h", "")

	// Each operator lists only their own publishes. The admin lists all, with who made them.
	if list := listPublishes(t, w, "alice"); len(list) != 1 || list[0].ID != alicePub.ID {
		t.Errorf("alice's publishes = %+v, want only her own", list)
	}
	if list := listPublishes(t, w, "dave"); len(list) != 1 || list[0].ID != davePub.ID {
		t.Errorf("dave's publishes = %+v, want only his own", list)
	}
	all := listPublishes(t, w, "root")
	if len(all) != 3 {
		t.Fatalf("root sees %d publishes, want 3", len(all))
	}
	for _, p := range all {
		if p.CreatedByName == nil || *p.CreatedByName == "" {
			t.Errorf("publish %s has no creator name", p.ID)
		}
	}

	// Revoking or deleting someone else's publish is "not found", and changes nothing.
	if code := sendJSON(t, w.clients["dave"], w.srv, "POST", "/api/publishes/"+alicePub.ID+"/revoke", nil, nil); code != http.StatusNotFound {
		t.Errorf("dave revoking alice's publish: status = %d, want 404", code)
	}
	if code := sendJSON(t, w.clients["dave"], w.srv, "DELETE", "/api/publishes/"+alicePub.ID, nil, nil); code != http.StatusNotFound {
		t.Errorf("dave deleting alice's publish: status = %d, want 404", code)
	}
	if resp, _ := publicGet(t, w.srv, "/pub/"+alicePub.Token, nil); resp.StatusCode != http.StatusOK {
		t.Errorf("alice's link after dave's attempts: status = %d, want 200", resp.StatusCode)
	}
	// An admin may revoke anyone's.
	if code := sendJSON(t, w.clients["root"], w.srv, "POST", "/api/publishes/"+davePub.ID+"/revoke", nil, nil); code != http.StatusOK {
		t.Errorf("root revoking dave's publish: status = %d, want 200", code)
	}
	_ = rootPub
}

func TestRevokedExpiredAndUnknownLinksAnswerTheSame(t *testing.T) {
	w := newPermWorld(t)
	file := uploaded(t, w, "alice", "tool", "data")
	_, revoked := publish(t, w, "alice", file.ID, "never", "")
	_, expired := publish(t, w, "alice", file.ID, "1h", "")
	_, active := publish(t, w, "alice", file.ID, "never", "")

	var revokedView publishView
	if code := sendJSON(t, w.clients["alice"], w.srv, "POST", "/api/publishes/"+revoked.ID+"/revoke", nil, &revokedView); code != http.StatusOK {
		t.Fatalf("revoke: status = %d, want 200", code)
	}
	if revokedView.Status != "revoked" || revokedView.RevokedAt == nil {
		t.Errorf("revoked publish = %+v", revokedView)
	}
	if code := sendJSON(t, w.clients["alice"], w.srv, "POST", "/api/publishes/"+revoked.ID+"/revoke", nil, nil); code != http.StatusConflict {
		t.Errorf("second revoke: status = %d, want 409", code)
	}
	// The hour passes.
	mustExec(t, w.s.db, `UPDATE published_files SET expires_at = ? WHERE id = ?`, time.Now().Add(-time.Minute).Unix(), expired.ID)

	// The same answer for all three, so it does not say which tokens ever existed.
	unknown := strings.Repeat("ab", 32)
	var answers []string
	for _, token := range []string{revoked.Token, expired.Token, unknown} {
		resp, body := publicGet(t, w.srv, "/pub/"+token+"/tool", nil)
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("token %.6s…: status = %d, want 404", token, resp.StatusCode)
		}
		answers = append(answers, body)
	}
	if answers[0] != answers[1] || answers[1] != answers[2] {
		t.Errorf("the three 404 answers differ: %q", answers)
	}
	if resp, _ := publicGet(t, w.srv, "/pub/"+active.Token, nil); resp.StatusCode != http.StatusOK {
		t.Errorf("active token: status = %d, want 200", resp.StatusCode)
	}

	// The list tells them apart, and the other links did not count a download.
	byID := map[string]publishView{}
	for _, p := range listPublishes(t, w, "alice") {
		byID[p.ID] = p
	}
	if byID[revoked.ID].Status != "revoked" || byID[expired.ID].Status != "expired" || byID[active.ID].Status != "active" {
		t.Errorf("statuses = %s, %s, %s; want revoked, expired, active", byID[revoked.ID].Status, byID[expired.ID].Status, byID[active.ID].Status)
	}
	if byID[revoked.ID].Downloads != 0 || byID[expired.ID].Downloads != 0 {
		t.Error("a refused request counted as a download")
	}

	var unpublished bool
	for _, r := range auditRows(t, w.s.db) {
		if r.Action == "file_unpublish" && strings.Contains(r.Detail, "file=tool") {
			unpublished = true
		}
	}
	if !unpublished {
		t.Error("no file_unpublish entry in the audit log")
	}
}

func TestOnlyAnInactiveLinkCanBeDeleted(t *testing.T) {
	w := newPermWorld(t)
	file := uploaded(t, w, "alice", "tool", "data")
	_, p := publish(t, w, "alice", file.ID, "never", "")

	if code := sendJSON(t, w.clients["alice"], w.srv, "DELETE", "/api/publishes/"+p.ID, nil, nil); code != http.StatusConflict {
		t.Errorf("deleting an active link: status = %d, want 409", code)
	}
	sendJSON(t, w.clients["alice"], w.srv, "POST", "/api/publishes/"+p.ID+"/revoke", nil, nil)
	if code := sendJSON(t, w.clients["alice"], w.srv, "DELETE", "/api/publishes/"+p.ID, nil, nil); code != http.StatusNoContent {
		t.Errorf("deleting a revoked link: status = %d, want 204", code)
	}
	if list := listPublishes(t, w, "alice"); len(list) != 0 {
		t.Errorf("list after delete = %+v, want none", list)
	}
	if code := sendJSON(t, w.clients["alice"], w.srv, "DELETE", "/api/publishes/"+p.ID, nil, nil); code != http.StatusNotFound {
		t.Errorf("deleting twice: status = %d, want 404", code)
	}

	// An expired link may be deleted without revoking it.
	_, q := publish(t, w, "alice", file.ID, "15m", "")
	mustExec(t, w.s.db, `UPDATE published_files SET expires_at = ? WHERE id = ?`, time.Now().Add(-time.Second).Unix(), q.ID)
	if code := sendJSON(t, w.clients["alice"], w.srv, "DELETE", "/api/publishes/"+q.ID, nil, nil); code != http.StatusNoContent {
		t.Errorf("deleting an expired link: status = %d, want 204", code)
	}
}

func TestAnUploadWithAnActiveLinkCannotBeDeleted(t *testing.T) {
	w := newPermWorld(t)
	file := uploaded(t, w, "alice", "tool", "data")
	_, p := publish(t, w, "alice", file.ID, "never", "")
	blob := filepath.Join(w.s.filesDir, file.SHA256)

	// The Uploads page shows it as in use.
	inUse := func() bool {
		var files []fileView
		getJSON(t, w.clients["root"], w.srv, "/api/files", &files)
		for _, f := range files {
			if f.ID == file.ID {
				return f.InUse
			}
		}
		t.Fatal("the upload is not listed")
		return false
	}
	if !inUse() {
		t.Error("a published upload is not marked in_use")
	}
	if code := sendJSON(t, w.clients["root"], w.srv, "DELETE", "/api/files/"+file.ID, nil, nil); code != http.StatusConflict {
		t.Errorf("deleting a published upload: status = %d, want 409", code)
	}
	if _, err := os.Stat(blob); err != nil {
		t.Errorf("the blob is gone after a refused delete: %v", err)
	}

	// Once the link is revoked the upload can go, and the link's record goes with it.
	sendJSON(t, w.clients["alice"], w.srv, "POST", "/api/publishes/"+p.ID+"/revoke", nil, nil)
	if inUse() {
		t.Error("a revoked link still marks the upload in_use")
	}
	if code := sendJSON(t, w.clients["root"], w.srv, "DELETE", "/api/files/"+file.ID, nil, nil); code != http.StatusNoContent {
		t.Fatalf("deleting after revoke: status = %d, want 204", code)
	}
	if _, err := os.Stat(blob); !os.IsNotExist(err) {
		t.Errorf("the blob is still on disk: %v", err)
	}
	if n := count(t, w.s.db, `SELECT COUNT(*) FROM published_files`); n != 0 {
		t.Errorf("%d publish rows left for a deleted upload", n)
	}

	// An expired link does not hold an upload either.
	again := uploaded(t, w, "alice", "tool", "other data")
	_, q := publish(t, w, "alice", again.ID, "15m", "")
	mustExec(t, w.s.db, `UPDATE published_files SET expires_at = ? WHERE id = ?`, time.Now().Add(-time.Second).Unix(), q.ID)
	if code := sendJSON(t, w.clients["root"], w.srv, "DELETE", "/api/files/"+again.ID, nil, nil); code != http.StatusNoContent {
		t.Errorf("deleting after expiry: status = %d, want 204", code)
	}
}

func TestGuessingLinksIsSlowedDown(t *testing.T) {
	w := newPermWorld(t)
	file := uploaded(t, w, "alice", "tool", "data")
	_, p := publish(t, w, "alice", file.ID, "never", "")

	// Not a token we could have made: refused without a database lookup, but counted.
	var last *http.Response
	for i := 0; i < freeAttempts+1; i++ {
		last, _ = publicGet(t, w.srv, "/pub/not-a-token", nil)
		if last.StatusCode != http.StatusNotFound {
			t.Fatalf("attempt %d: status = %d, want 404", i+1, last.StatusCode)
		}
	}
	resp, _ := publicGet(t, w.srv, "/pub/"+strings.Repeat("0", 64), nil)
	if resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Retry-After") == "" {
		t.Errorf("after %d misses: status = %d, Retry-After = %q, want 429 with a delay", freeAttempts+1, resp.StatusCode, resp.Header.Get("Retry-After"))
	}
	// Even the real link waits, from that address.
	if resp, _ := publicGet(t, w.srv, "/pub/"+p.Token, nil); resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("real link while limited: status = %d, want 429", resp.StatusCode)
	}
}

func TestSuccessfulDownloadsAreNotLimited(t *testing.T) {
	w := newPermWorld(t)
	file := uploaded(t, w, "alice", "tool", "data")
	_, p := publish(t, w, "alice", file.ID, "never", "")
	for i := 0; i < 20; i++ {
		if resp, _ := publicGet(t, w.srv, "/pub/"+p.Token, nil); resp.StatusCode != http.StatusOK {
			t.Fatalf("download %d: status = %d, want 200", i+1, resp.StatusCode)
		}
	}
}
