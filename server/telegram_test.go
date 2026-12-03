package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// Tests for Telegram (M15, D-80, D-88). The Bot API is a fake in the test: a small HTTP server
// that knows one token, answers getMe, hands out the updates a test puts in, and records the
// messages it was asked to send.

const testBotToken = "123456789:AAEhBP0av28cxIHDnVdwexsZxjDpubbl2yU"

type fakeSent struct {
	chat int64
	text string
}

type fakeTelegram struct {
	srv     *httptest.Server
	updates chan string // raw JSON of an update
	mu      sync.Mutex
	sent    []fakeSent
	nextID  int
	refuse  bool // sendMessage answers with an error
}

func newFakeTelegram(t *testing.T) *fakeTelegram {
	t.Helper()
	f := &fakeTelegram{updates: make(chan string, 16)}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		rest, ok := strings.CutPrefix(r.URL.Path, "/bot"+testBotToken+"/")
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"ok":false,"description":"Unauthorized"}`)
			return
		}
		switch rest {
		case "getMe":
			fmt.Fprint(w, `{"ok":true,"result":{"username":"headnode_test_bot"}}`)
		case "getUpdates":
			// Like the real one, it holds the request until there is news, but not for 30 s.
			select {
			case u := <-f.updates:
				fmt.Fprintf(w, `{"ok":true,"result":[%s]}`, u)
			case <-time.After(100 * time.Millisecond):
				fmt.Fprint(w, `{"ok":true,"result":[]}`)
			case <-r.Context().Done():
			}
		case "sendMessage":
			var req struct {
				ChatID int64  `json:"chat_id"`
				Text   string `json:"text"`
			}
			json.NewDecoder(r.Body).Decode(&req)
			f.mu.Lock()
			refuse := f.refuse
			if !refuse {
				f.sent = append(f.sent, fakeSent{req.ChatID, req.Text})
			}
			f.mu.Unlock()
			if refuse {
				fmt.Fprint(w, `{"ok":false,"description":"Forbidden: bot was blocked by the user"}`)
				return
			}
			fmt.Fprint(w, `{"ok":true,"result":{}}`)
		default:
			fmt.Fprint(w, `{"ok":false,"description":"unknown method"}`)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// say puts a message from a chat in the fake's updates.
func (f *fakeTelegram) say(chat int64, chatType, text string) {
	f.mu.Lock()
	f.nextID++
	id := f.nextID
	f.mu.Unlock()
	f.updates <- fmt.Sprintf(`{"update_id":%d,"message":{"text":%q,"chat":{"id":%d,"type":%q}}}`, id, text, chat, chatType)
}

func (f *fakeTelegram) messagesTo(chat int64) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, m := range f.sent {
		if m.chat == chat {
			out = append(out, m.text)
		}
	}
	return out
}

func (f *fakeTelegram) total() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sent)
}

// newTelegramWorld is the permWorld with a data folder and the bot's address pointed at the
// fake, and the sending and reading running until the test ends. It sets no token.
func newTelegramWorld(t *testing.T) (*permWorld, *fakeTelegram, string) {
	t.Helper()
	w := newPermWorld(t)
	f := newFakeTelegram(t)
	dir := t.TempDir()
	if err := w.s.UseDataDir(dir); err != nil {
		t.Fatal(err)
	}
	w.s.telegram.api = f.srv.URL
	w.s.telegram.pollSeconds = 0
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go w.s.RunTelegram(ctx)
	return w, f, dir
}

func setBotToken(t *testing.T, w *permWorld) {
	t.Helper()
	if code := sendJSON(t, w.clients["root"], w.srv, "PUT", "/api/settings/telegram", map[string]any{"token": testBotToken}, nil); code != http.StatusOK {
		t.Fatalf("set the token: status %d", code)
	}
}

// linkChat links a chat to a user the way a person does: asks for the link, "presses Start".
func linkChat(t *testing.T, w *permWorld, f *fakeTelegram, who string, chat int64) {
	t.Helper()
	var link struct {
		URL string `json:"url"`
	}
	if code := sendJSON(t, w.clients[who], w.srv, "POST", "/api/me/telegram/link", nil, &link); code != http.StatusOK {
		t.Fatalf("%s: link: status %d", who, code)
	}
	_, code, found := strings.Cut(link.URL, "?start=")
	if !found {
		t.Fatalf("the link %q has no start code", link.URL)
	}
	f.say(chat, "private", "/start "+code)
	id := userIDOf(t, w.s.db, who)
	waitFor(t, who+" to be linked", func() bool {
		got, ok, _ := w.s.linkedChat(id)
		return ok && got == chat
	})
}

// ------------------------------------------------------------- the token

func TestBotTokenIsWriteOnly(t *testing.T) {
	w, f, dir := newTelegramWorld(t)

	// Only administrators.
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/settings/telegram"}, {"PUT", "/api/settings/telegram"},
		{"DELETE", "/api/settings/telegram"}, {"POST", "/api/settings/telegram/test"},
	} {
		if code := sendJSON(t, w.clients["alice"], w.srv, c.method, c.path, map[string]any{"token": testBotToken}, nil); code != http.StatusForbidden {
			t.Errorf("alice %s %s: status = %d, want 403", c.method, c.path, code)
		}
	}

	// Bad shapes, and a token Telegram does not know.
	for _, token := range []string{"", "not a token", "123:short", testBotToken + "x" + strings.Repeat("y", 70)} {
		if code := sendJSON(t, w.clients["root"], w.srv, "PUT", "/api/settings/telegram", map[string]any{"token": token}, nil); code != http.StatusBadRequest {
			t.Errorf("token %q: status = %d, want 400", token, code)
		}
	}
	wrong := "999999999:AAEhBP0av28cxIHDnVdwexsZxjDpubbl2yU"
	resp := rawRequest(t, w, "root", "PUT", "/api/settings/telegram", map[string]any{"token": wrong})
	if resp.code != http.StatusBadRequest || !strings.Contains(resp.body, "Unauthorized") || strings.Contains(resp.body, wrong) {
		t.Errorf("a token Telegram refuses: status %d, body %q, want 400 with Telegram's words and no token", resp.code, resp.body)
	}
	if _, err := os.Stat(filepath.Join(dir, telegramTokenFile)); err == nil {
		t.Error("a refused token was saved")
	}

	// The right one.
	resp = rawRequest(t, w, "root", "PUT", "/api/settings/telegram", map[string]any{"token": testBotToken})
	if resp.code != http.StatusOK || strings.Contains(resp.body, testBotToken) || !strings.Contains(resp.body, `"bot":"headnode_test_bot"`) {
		t.Fatalf("the right token: status %d, body %q, want 200 with the bot's name and no token", resp.code, resp.body)
	}
	resp = rawRequest(t, w, "root", "GET", "/api/settings/telegram", nil)
	if resp.code != http.StatusOK || strings.Contains(resp.body, testBotToken) || !strings.Contains(resp.body, `"configured":true`) {
		t.Errorf("reading the settings: status %d, body %q", resp.code, resp.body)
	}

	// Kept in a file only the server may read, and nowhere else.
	data, err := os.ReadFile(filepath.Join(dir, telegramTokenFile))
	if err != nil || strings.TrimSpace(string(data)) != testBotToken {
		t.Errorf("the token file holds %q (%v)", data, err)
	}
	if info, err := os.Stat(filepath.Join(dir, telegramTokenFile)); err != nil {
		t.Error(err)
	} else if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("the token file has mode %v, want 0600", info.Mode().Perm())
	}
	for _, r := range auditRows(t, w.s.db) {
		if strings.Contains(r.Detail, testBotToken) || strings.Contains(r.Detail, strings.Split(testBotToken, ":")[1]) {
			t.Errorf("the audit log holds the token: %+v", r)
		}
	}
	if !hasAudit(t, w.s, "telegram_token_set") {
		t.Error("no telegram_token_set line in the audit log")
	}
	var inDB int
	w.s.db.QueryRow(`SELECT COUNT(*) FROM settings WHERE value LIKE ?`, "%"+strings.Split(testBotToken, ":")[1]+"%").Scan(&inDB)
	if inDB != 0 {
		t.Error("the token is in the database")
	}
	_ = f
}

// Go puts the address of a failed request in its error, and the token is in the address.
func TestATelegramErrorNeverHoldsTheToken(t *testing.T) {
	w, f, _ := newTelegramWorld(t)
	f.srv.Close() // nobody answers
	resp := rawRequest(t, w, "root", "PUT", "/api/settings/telegram", map[string]any{"token": testBotToken})
	if resp.code != http.StatusBadRequest || strings.Contains(resp.body, testBotToken) || strings.Contains(resp.body, "AAEhBP0av28") {
		t.Errorf("status %d, body %q, want 400 with no token in it", resp.code, resp.body)
	}
	err := w.s.telegram.call(context.Background(), testBotToken, "getMe", struct{}{}, nil)
	if err == nil || strings.Contains(err.Error(), "AAEhBP0av28") {
		t.Errorf("error = %v, want an error without the token", err)
	}
}

func TestRemovingTheToken(t *testing.T) {
	w, _, dir := newTelegramWorld(t)
	setBotToken(t, w)
	if code := sendJSON(t, w.clients["root"], w.srv, "DELETE", "/api/settings/telegram", nil, nil); code != http.StatusNoContent {
		t.Fatalf("status %d, want 204", code)
	}
	if _, err := os.Stat(filepath.Join(dir, telegramTokenFile)); err == nil {
		t.Error("the token file is still there")
	}
	if w.s.telegram.currentToken() != "" {
		t.Error("the token is still in use")
	}
	if !hasAudit(t, w.s, "telegram_token_clear") {
		t.Error("no telegram_token_clear line in the audit log")
	}
}

func TestTheTokenSurvivesARestart(t *testing.T) {
	w, _, dir := newTelegramWorld(t)
	setBotToken(t, w)
	again := New(w.s.db)
	if err := again.UseDataDir(dir); err != nil {
		t.Fatal(err)
	}
	if again.telegram.currentToken() != testBotToken {
		t.Error("a new server does not read the token file")
	}
}

func TestPublicAddress(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"https://hn.example.com", "https://hn.example.com"},
		{"https://hn.example.com/", "https://hn.example.com"},
		{" http://localhost:8080 ", "http://localhost:8080"},
		{"https://hn.example.com/base", "https://hn.example.com/base"},
	} {
		if got, ok := cleanPublicURL(c.in); !ok || got != c.want {
			t.Errorf("cleanPublicURL(%q) = %q, %v, want %q", c.in, got, ok, c.want)
		}
	}
	for _, in := range []string{"", "javascript:alert(1)", "ftp://x.example", "https://", "https://u:p@x.example", "https://x.example/?a=b", "https://x.example/#f", "https://x .example", "x.example"} {
		if got, ok := cleanPublicURL(in); ok {
			t.Errorf("cleanPublicURL(%q) = %q, want it refused", in, got)
		}
	}

	w, _, _ := newTelegramWorld(t)
	if code := sendJSON(t, w.clients["root"], w.srv, "PUT", "/api/settings/telegram", map[string]any{"public_url": "javascript:alert(1)"}, nil); code != http.StatusBadRequest {
		t.Errorf("a bad address: status %d, want 400", code)
	}
	if code := sendJSON(t, w.clients["root"], w.srv, "PUT", "/api/settings/telegram", map[string]any{}, nil); code != http.StatusBadRequest {
		t.Errorf("nothing to set: status %d, want 400", code)
	}
	var got telegramSettingsView
	if code := sendJSON(t, w.clients["root"], w.srv, "PUT", "/api/settings/telegram", map[string]any{"public_url": "https://hn.example.com/"}, &got); code != http.StatusOK || got.PublicURL != "https://hn.example.com" {
		t.Errorf("saving the address: status %d, %+v", code, got)
	}
	if code := sendJSON(t, w.clients["root"], w.srv, "PUT", "/api/settings/telegram", map[string]any{"public_url": ""}, &got); code != http.StatusOK || got.PublicURL != "" {
		t.Errorf("removing the address: status %d, %+v", code, got)
	}
}

func TestRetryDelay(t *testing.T) {
	want := []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second, 40 * time.Second, time.Minute, time.Minute, time.Minute}
	for i, w := range want {
		if got := retryDelay(i + 1); got != w {
			t.Errorf("retryDelay(%d) = %v, want %v", i+1, got, w)
		}
	}
}

// ------------------------------------------------------------- linking

func TestLinkingAChat(t *testing.T) {
	w, f, _ := newTelegramWorld(t)

	// No bot yet: nothing to connect.
	var me struct {
		Available bool `json:"available"`
		Linked    bool `json:"linked"`
	}
	getJSON(t, w.clients["alice"], w.srv, "/api/me/telegram", &me)
	if me.Available || me.Linked {
		t.Errorf("before the token: %+v, want neither", me)
	}
	if code := sendJSON(t, w.clients["alice"], w.srv, "POST", "/api/me/telegram/link", nil, nil); code != http.StatusConflict {
		t.Errorf("link with no bot: status %d, want 409", code)
	}

	setBotToken(t, w)
	var link struct {
		URL       string    `json:"url"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if code := sendJSON(t, w.clients["alice"], w.srv, "POST", "/api/me/telegram/link", nil, &link); code != http.StatusOK {
		t.Fatalf("link: status %d", code)
	}
	if !strings.HasPrefix(link.URL, "https://t.me/headnode_test_bot?start=") || time.Until(link.ExpiresAt) < 9*time.Minute || time.Until(link.ExpiresAt) > 11*time.Minute {
		t.Errorf("link = %+v, want a t.me link for the bot that is good for about ten minutes", link)
	}
	_, code, _ := strings.Cut(link.URL, "?start=")
	var stored string
	w.s.db.QueryRow(`SELECT code_hash FROM telegram_codes`).Scan(&stored)
	if stored == "" || stored == code {
		t.Errorf("the code is stored as %q: it must be a hash, never the code", stored)
	}

	// Messages that are not a /start with a code do nothing, and get no answer.
	f.say(501, "private", "hello")
	f.say(501, "private", "/start")
	f.say(501, "private", "/start not-the-code")
	f.say(501, "group", "/start "+code) // the right code in a group chat
	time.Sleep(500 * time.Millisecond)
	if _, ok, _ := w.s.linkedChat(userIDOf(t, w.s.db, "alice")); ok || f.total() != 0 {
		t.Fatalf("a message that is not a link linked a chat (or was answered): %d sent", f.total())
	}

	// The right one, in a private chat.
	f.say(501, "private", "/start "+code)
	waitFor(t, "the chat to be linked", func() bool {
		_, ok, _ := w.s.linkedChat(userIDOf(t, w.s.db, "alice"))
		return ok
	})
	waitFor(t, "the confirmation", func() bool { return len(f.messagesTo(501)) == 1 })
	if !strings.Contains(f.messagesTo(501)[0], "alice") {
		t.Errorf("confirmation = %q, want it to say who the chat is linked to", f.messagesTo(501)[0])
	}
	getJSON(t, w.clients["alice"], w.srv, "/api/me/telegram", &me)
	if !me.Available || !me.Linked {
		t.Errorf("after linking: %+v, want available and linked", me)
	}
	if !hasAudit(t, w.s, "telegram_link") {
		t.Error("no telegram_link line in the audit log")
	}

	// The code works once.
	f.say(502, "private", "/start "+code)
	time.Sleep(500 * time.Millisecond)
	var others int
	w.s.db.QueryRow(`SELECT COUNT(*) FROM telegram_links WHERE chat_id = 502`).Scan(&others)
	if others != 0 {
		t.Error("a used code linked another chat")
	}

	// Unlinking.
	if code := sendJSON(t, w.clients["alice"], w.srv, "DELETE", "/api/me/telegram", nil, nil); code != http.StatusNoContent {
		t.Errorf("unlink: status %d, want 204", code)
	}
	getJSON(t, w.clients["alice"], w.srv, "/api/me/telegram", &me)
	if me.Linked {
		t.Error("still linked after unlinking")
	}
	if code := sendJSON(t, w.clients["alice"], w.srv, "DELETE", "/api/me/telegram", nil, nil); code != http.StatusNoContent {
		t.Errorf("unlinking twice: status %d, want 204", code)
	}
	unlinks := 0
	for _, r := range auditRows(t, w.s.db) {
		if r.Action == "telegram_unlink" {
			unlinks++
		}
	}
	if unlinks != 1 {
		t.Errorf("%d telegram_unlink lines, want 1", unlinks)
	}
}

func TestACodeExpiresAndTheNewestReplacesTheOld(t *testing.T) {
	w, f, _ := newTelegramWorld(t)
	setBotToken(t, w)
	alice := userIDOf(t, w.s.db, "alice")

	old, _, err := w.s.newLinkCode(alice, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	fresh, _, err := w.s.newLinkCode(alice, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	f.say(601, "private", "/start "+old)
	time.Sleep(400 * time.Millisecond)
	if _, ok, _ := w.s.linkedChat(alice); ok {
		t.Fatal("a code that was replaced still worked")
	}

	mustExec(t, w.s.db, `UPDATE telegram_codes SET expires_at = ?`, time.Now().Add(-time.Minute).Unix())
	f.say(601, "private", "/start "+fresh)
	time.Sleep(400 * time.Millisecond)
	if _, ok, _ := w.s.linkedChat(alice); ok {
		t.Error("an expired code worked")
	}
}

func TestADisabledUserCannotLink(t *testing.T) {
	w, f, _ := newTelegramWorld(t)
	setBotToken(t, w)
	bob := userIDOf(t, w.s.db, "bob")
	code, _, err := w.s.newLinkCode(bob, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, w.s.db, `UPDATE users SET disabled = 1 WHERE id = ?`, bob)
	f.say(701, "private", "/start "+code)
	time.Sleep(400 * time.Millisecond)
	if _, ok, _ := w.s.linkedChat(bob); ok {
		t.Error("a disabled user linked a chat")
	}
}

func TestAChatBelongsToOneUser(t *testing.T) {
	w, f, _ := newTelegramWorld(t)
	setBotToken(t, w)
	linkChat(t, w, f, "alice", 801)
	linkChat(t, w, f, "bob", 801) // the same chat: the newest link wins
	if _, ok, _ := w.s.linkedChat(userIDOf(t, w.s.db, "alice")); ok {
		t.Error("alice is still linked to a chat that bob took")
	}
	if chat, ok, _ := w.s.linkedChat(userIDOf(t, w.s.db, "bob")); !ok || chat != 801 {
		t.Errorf("bob's chat = %d, %v, want 801", chat, ok)
	}
}

// ------------------------------------------------------------- sending

func TestAlertsGoToWhoMaySeeTheHost(t *testing.T) {
	w, f, _ := newTelegramWorld(t)
	setBotToken(t, w)
	if code := sendJSON(t, w.clients["root"], w.srv, "PUT", "/api/settings/telegram", map[string]any{"public_url": "https://hn.example.com"}, nil); code != http.StatusOK {
		t.Fatalf("set the address: status %d", code)
	}
	linkChat(t, w, f, "alice", 11) // operator of Office
	linkChat(t, w, f, "bob", 12)   // viewer of Office: sees the host, so hears about it
	linkChat(t, w, f, "carol", 13) // Lab: does not see web-01
	linkChat(t, w, f, "root", 14)  // an administrator sees every host
	// Each link is answered with a message: count from after the four have arrived.
	waitFor(t, "the four confirmations", func() bool { return f.total() == 4 })
	base := f.total()

	web := connectAgentAs(t, w, "web-01", validHello())
	sendHeartbeat(t, w, "web-01", web, diskAt(95))
	now := time.Now()
	w.s.alerts.evaluate(now)
	waitFor(t, "three messages", func() bool { return f.total() == base+3 })
	time.Sleep(300 * time.Millisecond) // and no fourth
	if f.total() != base+3 {
		t.Fatalf("%d messages, want 3 (alice, bob, root)", f.total()-base)
	}
	for _, chat := range []int64{11, 12, 14} {
		msgs := f.messagesTo(chat)
		last := msgs[len(msgs)-1]
		for _, want := range []string{"[CRITICAL] Disk full: web-01", "95%", "https://hn.example.com/#/hosts/" + w.hosts["web-01"]} {
			if !strings.Contains(last, want) {
				t.Errorf("message to chat %d = %q, want it to contain %q", chat, last, want)
			}
		}
	}
	if got := f.messagesTo(13); len(got) != 1 { // only its confirmation
		t.Errorf("carol, who cannot see web-01, was sent %q", got)
	}

	// Resolved: a second message, and a user who is disabled now hears nothing.
	mustExec(t, w.s.db, `UPDATE users SET disabled = 1 WHERE username = 'bob'`)
	sendHeartbeat(t, w, "web-01", web, diskAt(10))
	w.s.alerts.evaluate(now.Add(time.Minute))
	waitFor(t, "the resolved messages", func() bool { return f.total() == base+3+2 })
	time.Sleep(300 * time.Millisecond)
	if f.total() != base+5 {
		t.Errorf("%d messages after resolving, want 2 more (alice, root)", f.total()-base-3)
	}
	if got := f.messagesTo(11); !strings.HasPrefix(got[len(got)-1], "[RESOLVED] Disk full: web-01") {
		t.Errorf("last message to alice = %q, want a RESOLVED one", got[len(got)-1])
	}
	if got := f.messagesTo(12); len(got) != 2 { // the confirmation and the first alert, nothing after bob was disabled
		t.Errorf("bob, disabled, was sent %d messages, want 2", len(got))
	}
}

// An alert that opened before there was a bot is not lost: it is offered again at every look,
// and goes out once a token is set.
func TestAnAlertWaitsForTheBot(t *testing.T) {
	w, f, _ := newTelegramWorld(t)
	web := connectAgentAs(t, w, "web-01", validHello())
	sendHeartbeat(t, w, "web-01", web, diskAt(95))
	now := time.Now()
	w.s.alerts.evaluate(now)
	a := wantOneOpen(t, w, ruleDiskFull, "web-01")
	if got, _, _ := w.s.loadAlert(a.ID); got.Notified {
		t.Fatal("the alert counts as sent with no bot")
	}

	setBotToken(t, w)
	linkChat(t, w, f, "alice", 21)
	base := f.total()
	w.s.alerts.evaluate(now.Add(time.Minute))
	waitFor(t, "the message", func() bool { return f.total() > base })
	if got, _, _ := w.s.loadAlert(a.ID); !got.Notified {
		t.Error("the alert is not marked as sent")
	}
}

func TestTheTestMessage(t *testing.T) {
	w, f, _ := newTelegramWorld(t)
	if code := sendJSON(t, w.clients["root"], w.srv, "POST", "/api/settings/telegram/test", nil, nil); code != http.StatusConflict {
		t.Errorf("with no bot: status %d, want 409", code)
	}
	setBotToken(t, w)
	if code := sendJSON(t, w.clients["root"], w.srv, "POST", "/api/settings/telegram/test", nil, nil); code != http.StatusConflict {
		t.Errorf("with no chat linked: status %d, want 409", code)
	}
	linkChat(t, w, f, "root", 31)
	waitFor(t, "the confirmation", func() bool { return len(f.messagesTo(31)) == 1 })
	base := len(f.messagesTo(31))
	if code := sendJSON(t, w.clients["root"], w.srv, "POST", "/api/settings/telegram/test", nil, nil); code != http.StatusOK {
		t.Fatalf("status %d, want 200", code)
	}
	if len(f.messagesTo(31)) != base+1 {
		t.Error("the test message did not arrive")
	}

	f.mu.Lock()
	f.refuse = true
	f.mu.Unlock()
	resp := rawRequest(t, w, "root", "POST", "/api/settings/telegram/test", nil)
	if resp.code != http.StatusBadGateway || !strings.Contains(resp.body, "blocked") {
		t.Errorf("a refused message: status %d, body %q, want 502 with Telegram's words", resp.code, resp.body)
	}
}

// ------------------------------------------------------------- helper

type rawResponse struct {
	code int
	body string
}

// rawRequest is sendJSON that keeps the body as text, for tests that look for what must not be in it.
func rawRequest(t *testing.T, w *permWorld, who, method, path string, body any) rawResponse {
	t.Helper()
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	req, err := http.NewRequest(method, w.srv.URL+path, strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", w.srv.URL)
	req.Header.Set("Content-Type", "application/json")
	resp, err := w.clients[who].Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	text, _ := io.ReadAll(resp.Body)
	return rawResponse{resp.StatusCode, string(text)}
}
