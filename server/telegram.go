package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Telegram (M15, D-80, D-88): the one channel alerts go out on. The server talks to the Bot
// API with plain net/http, outbound only: it reads what people say to the bot by long polling
// (`getUpdates`), so there is no webhook and no new public endpoint. It reads exactly one
// thing, `/start <code>`, which is how a person links their chat to their account; every
// other message is ignored. It writes exactly two things: the alerts, and the answer to a
// successful link.

const (
	telegramTokenFile = "telegram-token" // in the data folder, mode 0600
	linkCodeValidity  = 10 * time.Minute
	maxTelegramText   = 4000 // the Bot API takes 4096 characters
)

// telegram is the bot: its token, and the queue of messages to send. Everything else (who is
// linked, the codes) is in the database.
type telegram struct {
	s      *Server
	api    string       // the Bot API's address; a field so that a test can point it at a fake
	client *http.Client // never follows a redirect: the token is in the address
	// How long getUpdates may wait for news, in seconds. Telegram holds the request until
	// something arrives, so 30 means one request every 30 seconds when nobody writes.
	pollSeconds int

	mu    sync.Mutex
	dir   string // the data folder, "" until UseDataDir
	token string // "" = no bot yet
	bot   string // the bot's username, which the link needs; learnt with getMe

	queue chan telegramMessage
	wake  chan struct{} // the token changed: the poller need not wait out its sleep
}

type telegramMessage struct {
	alert    alertRow
	resolved bool
}

func newTelegram(s *Server) *telegram {
	return &telegram{
		s:           s,
		api:         "https://api.telegram.org",
		client:      &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		pollSeconds: 30,
		queue:       make(chan telegramMessage, 256),
		wake:        make(chan struct{}, 1),
	}
}

// UseDataDir says where the server keeps what is too secret for the database, which is the
// bot token (the same folder as the database and the uploaded files). It reads the token if
// there is one and connects the alerts to Telegram. It must be called before RunAlerts, so
// the alerts never run with half of this set.
func (s *Server) UseDataDir(dir string) error {
	t := s.telegram
	t.mu.Lock()
	t.dir = dir
	data, err := os.ReadFile(filepath.Join(dir, telegramTokenFile))
	switch {
	case err == nil:
		t.token = strings.TrimSpace(string(data))
	case !errors.Is(err, os.ErrNotExist):
		t.mu.Unlock()
		return fmt.Errorf("read the Telegram token: %w", err)
	}
	t.mu.Unlock()
	s.alerts.notify = t.enqueue
	return nil
}

func (t *telegram) currentToken() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.token
}

func (t *telegram) botName() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.bot
}

func (t *telegram) kick() {
	select {
	case t.wake <- struct{}{}:
	default:
	}
}

// setToken stores the token in a file only its owner may read, and makes it the one in use.
// Written beside the file and renamed over it, so there is never a moment with half a token,
// and never one where the file is readable by others.
func (t *telegram) setToken(token, bot string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.dir == "" {
		return errors.New("the server has no data folder to keep the token in")
	}
	path := filepath.Join(t.dir, telegramTokenFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(token+"\n"), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	t.token, t.bot = token, bot
	return nil
}

func (t *telegram) clearToken() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.dir != "" {
		if err := os.Remove(filepath.Join(t.dir, telegramTokenFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	t.token, t.bot = "", ""
	return nil
}

// ------------------------------------------------------------- the Bot API

// call asks the Bot API for one method. The token is in the address, and Go puts the address
// in the error of a failed request: that error is stripped to its cause here, so no log line
// or API answer can carry the token.
func (t *telegram) call(ctx context.Context, token, method string, params, result any) error {
	body, err := json.Marshal(params)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.api+"/bot"+token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("telegram %s: %w", method, withoutAddress(err))
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.client.Do(req)
	if err != nil {
		return fmt.Errorf("telegram %s: %w", method, withoutAddress(err))
	}
	defer resp.Body.Close()

	var answer struct {
		OK          bool            `json:"ok"`
		Description string          `json:"description"`
		Result      json.RawMessage `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&answer); err != nil {
		return fmt.Errorf("telegram %s: no usable answer (HTTP %d)", method, resp.StatusCode)
	}
	if !answer.OK {
		return fmt.Errorf("telegram %s: %s", method, answer.Description)
	}
	if result != nil {
		if err := json.Unmarshal(answer.Result, result); err != nil {
			return fmt.Errorf("telegram %s: unreadable result", method)
		}
	}
	return nil
}

// withoutAddress drops the address a *url.Error carries, and keeps what went wrong.
func withoutAddress(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// learnBot asks who the token belongs to. The link needs the bot's username.
func (t *telegram) learnBot(ctx context.Context, token string) (string, error) {
	var me struct {
		Username string `json:"username"`
	}
	if err := t.call(ctx, token, "getMe", struct{}{}, &me); err != nil {
		return "", err
	}
	if me.Username == "" {
		return "", errors.New("telegram getMe: the bot has no username")
	}
	return me.Username, nil
}

// ensureBot returns the bot's username, asking Telegram when it is not known yet.
func (t *telegram) ensureBot(ctx context.Context) (string, error) {
	token := t.currentToken()
	if token == "" {
		return "", errors.New("no bot token")
	}
	if name := t.botName(); name != "" {
		return name, nil
	}
	name, err := t.learnBot(ctx, token)
	if err != nil {
		return "", err
	}
	t.mu.Lock()
	if t.token == token { // not changed while we asked
		t.bot = name
	}
	t.mu.Unlock()
	return name, nil
}

func (t *telegram) sendMessage(ctx context.Context, token string, chatID int64, text string) error {
	if len(text) > maxTelegramText {
		text = text[:maxTelegramText]
	}
	// Plain text, no parse_mode: a host name or a detail is never read as markup.
	return t.call(ctx, token, "sendMessage", map[string]any{
		"chat_id": chatID, "text": text, "disable_web_page_preview": true,
	}, nil)
}

// ------------------------------------------------------------- reading: /start

type telegramUpdate struct {
	UpdateID int64 `json:"update_id"`
	Message  *struct {
		Text string `json:"text"`
		Chat struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		} `json:"chat"`
	} `json:"message"`
}

// RunTelegram reads what people write to the bot, and sends the alerts, until ctx ends. The
// server starts it once.
func (s *Server) RunTelegram(ctx context.Context) {
	t := s.telegram
	go t.sendLoop(ctx)

	var lastToken string
	var offset int64
	failures := 0
	for ctx.Err() == nil {
		token := t.currentToken()
		if token == "" {
			failures = 0
			t.sleep(ctx, time.Minute) // woken by kick when an administrator sets one
			continue
		}
		if token != lastToken {
			lastToken, offset = token, 0 // another bot: its updates are numbered on their own
		}
		if _, err := t.ensureBot(ctx); err != nil {
			failures++
			slog.Warn("telegram: cannot reach the bot", "err", err)
			t.sleep(ctx, retryDelay(failures))
			continue
		}

		var updates []telegramUpdate
		err := t.call(ctx, token, "getUpdates", map[string]any{
			"offset": offset, "timeout": t.pollSeconds, "allowed_updates": []string{"message"},
		}, &updates)
		if err != nil {
			if ctx.Err() == nil {
				failures++
				slog.Warn("telegram: reading updates failed", "err", err)
				t.sleep(ctx, retryDelay(failures))
			}
			continue
		}
		failures = 0
		for _, u := range updates {
			offset = u.UpdateID + 1
			t.handleUpdate(ctx, token, u)
		}
	}
}

// retryDelay is 5 s, 10 s, 20 s ... up to a minute: a broken token or a network that is down
// must not turn into a request every second.
func retryDelay(failures int) time.Duration {
	d := 5 * time.Second << min(failures-1, 4)
	return min(d, time.Minute)
}

// sleep waits, but wakes early when the token changes or the server stops.
func (t *telegram) sleep(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-t.wake:
	case <-timer.C:
	}
}

// handleUpdate reacts to one message: `/start <code>` in a private chat links it; anything
// else, from anyone, is ignored without an answer. The bot does not talk to strangers.
func (t *telegram) handleUpdate(ctx context.Context, token string, u telegramUpdate) {
	if u.Message == nil || u.Message.Chat.Type != "private" {
		return
	}
	command, code, _ := strings.Cut(strings.TrimSpace(u.Message.Text), " ")
	if command != "/start" && !strings.HasPrefix(command, "/start@") {
		return
	}
	code = strings.TrimSpace(code)
	if code == "" || len(code) > 64 {
		return
	}
	username, ok, err := t.s.consumeLinkCode(code, u.Message.Chat.ID)
	if err != nil {
		slog.Error("telegram: link", "err", err)
		return
	}
	if !ok {
		return
	}
	sendCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	text := "This chat is now linked to " + username + " on headnode. You will get a message here when something is wrong with a host you may see, and when it is fine again."
	if err := t.sendMessage(sendCtx, token, u.Message.Chat.ID, text); err != nil {
		slog.Warn("telegram: could not confirm a link", "err", err)
	}
}

// --------------------------------------------------------------- link codes

// newLinkCode makes a one-time code for a user, valid for ten minutes, and returns it. It is
// stored as a hash, like every secret here, and a user has one at a time: a new code replaces
// the old.
func (s *Server) newLinkCode(userID int64, now time.Time) (code string, expires time.Time, err error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, err
	}
	code = base64.RawURLEncoding.EncodeToString(raw) // 22 characters of A-Z a-z 0-9 - _, which a start link takes
	expires = now.Add(linkCodeValidity)
	_, err = s.db.Exec(
		`INSERT INTO telegram_codes (code_hash, user_id, expires_at) VALUES (?, ?, ?)
		 ON CONFLICT(user_id) DO UPDATE SET code_hash = excluded.code_hash, expires_at = excluded.expires_at`,
		hashSecret(code), userID, expires.Unix())
	return code, expires, err
}

// consumeLinkCode links the chat to the user the code was made for, and uses the code up. ok
// is false for a code that is unknown, used or expired, and for a user who is disabled now.
func (s *Server) consumeLinkCode(code string, chatID int64) (username string, ok bool, err error) {
	tx, err := s.db.Begin()
	if err != nil {
		return "", false, err
	}
	defer tx.Rollback()

	var userID, expires int64
	err = tx.QueryRow(`SELECT user_id, expires_at FROM telegram_codes WHERE code_hash = ?`, hashSecret(code)).Scan(&userID, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	// Used up whatever comes next: a code is for one try.
	if _, err := tx.Exec(`DELETE FROM telegram_codes WHERE user_id = ?`, userID); err != nil {
		return "", false, err
	}
	var disabled int
	if err := tx.QueryRow(`SELECT username, disabled FROM users WHERE id = ?`, userID).Scan(&username, &disabled); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, tx.Commit()
		}
		return "", false, err
	}
	if time.Now().Unix() >= expires || disabled == 1 {
		return "", false, tx.Commit() // the code is gone, nothing is linked
	}
	// A chat belongs to one user and a user has one chat: the newest link wins both ways.
	if _, err := tx.Exec(`DELETE FROM telegram_links WHERE user_id = ? OR chat_id = ?`, userID, chatID); err != nil {
		return "", false, err
	}
	if _, err := tx.Exec(`INSERT INTO telegram_links (user_id, chat_id, linked_at) VALUES (?, ?, ?)`, userID, chatID, time.Now().Unix()); err != nil {
		return "", false, err
	}
	if err := tx.Commit(); err != nil {
		return "", false, err
	}
	s.audit(userID, "", "telegram_link", "")
	return username, true, nil
}

// linkedChat is the chat a user linked, if any.
func (s *Server) linkedChat(userID int64) (chatID int64, ok bool, err error) {
	err = s.db.QueryRow(`SELECT chat_id FROM telegram_links WHERE user_id = ?`, userID).Scan(&chatID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return chatID, err == nil, err
}

// ------------------------------------------------------------------ sending

// enqueue is what the alerts call. It takes the message when there is a bot to send it with
// and room in the queue; otherwise it says no, and the alert is offered again at the next look.
func (t *telegram) enqueue(a alertRow, resolved bool) bool {
	if t.currentToken() == "" {
		return false
	}
	select {
	case t.queue <- telegramMessage{a, resolved}:
		return true
	default:
		slog.Warn("telegram: the queue is full, the message waits for the next look")
		return false
	}
}

func (t *telegram) sendLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case m := <-t.queue:
			t.deliver(ctx, m)
		}
	}
}

// deliver sends a message to every linked, enabled user who may see the host. Who may is asked
// now, not when the user linked: a person who lost access to a host stops hearing about it at
// once (D-80). A message that Telegram refuses is logged and not retried.
func (t *telegram) deliver(ctx context.Context, m telegramMessage) {
	token := t.currentToken()
	if token == "" {
		return
	}
	chats, err := t.recipients(m.alert.AgentID, alertAction(m.alert.Rule))
	if err != nil {
		slog.Error("telegram: find who to tell", "err", err)
		return
	}
	text := t.format(m)
	for _, chat := range chats {
		sendCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := t.sendMessage(sendCtx, token, chat, text)
		cancel()
		if err != nil {
			slog.Warn("telegram: could not send an alert", "err", err)
		}
	}
}

// recipients are the chats of the users who are linked, not disabled, and are allowed `need` on
// the host: seeing it, for most alerts (alertAction).
func (t *telegram) recipients(hostID string, need action) ([]int64, error) {
	s := t.s
	type linked struct {
		user user
		chat int64
	}
	rows, err := s.db.Query(
		`SELECT l.user_id, l.chat_id, u.is_admin FROM telegram_links l JOIN users u ON u.id = l.user_id WHERE u.disabled = 0`)
	if err != nil {
		return nil, err
	}
	var all []linked
	for rows.Next() {
		var l linked
		var admin int
		if err := rows.Scan(&l.user.ID, &l.chat, &admin); err != nil {
			rows.Close()
			return nil, err
		}
		l.user.IsAdmin = admin == 1
		all = append(all, l)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	var chats []int64
	for _, l := range all {
		allowed, err := s.can(l.user, hostID, need)
		if err != nil {
			return nil, err
		}
		if allowed {
			chats = append(chats, l.chat)
		}
	}
	return chats, nil
}

var alertTitles = map[string]string{
	ruleHostOffline: "Host offline",
	ruleDiskFull:    "Disk full",
	ruleMemoryFull:  "Memory full",
	ruleTunnelDown:  "Tunnel down",
	ruleServiceDown: "Service down",
}

// format is the text of a message: what, where, the value, and a link to the host's page when
// the administrator told the server its public address.
func (t *telegram) format(m telegramMessage) string {
	a := m.alert
	title := alertTitles[a.Rule]
	if title == "" {
		title = a.Rule
	}
	var b strings.Builder
	if m.resolved {
		b.WriteString("[RESOLVED] ")
	} else {
		b.WriteString("[" + strings.ToUpper(a.Severity) + "] ")
	}
	b.WriteString(title + ": " + t.s.hostLabel(a.AgentID))
	if !m.resolved && a.Detail != "" {
		b.WriteString("\n" + a.Detail)
	}
	if base := t.s.publicURL(); base != "" {
		b.WriteString("\n" + base + "/#/hosts/" + a.AgentID)
	}
	return b.String()
}

// ------------------------------------------------------------- the public address

const settingsPublicURLKey = "public_url"

// publicURL is the address people reach the dashboard at, for the links in messages, or ""
// when the administrator has not said.
func (s *Server) publicURL() string {
	var v string
	if err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, settingsPublicURLKey).Scan(&v); err != nil {
		return ""
	}
	return v
}

// cleanPublicURL checks an address typed by an administrator: http or https, a host, nothing
// else, and no closing slash. It goes into a message, never into a request.
func cleanPublicURL(raw string) (string, bool) {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" || len(raw) > 2048 {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(raw, " \t\r\n") {
		return "", false
	}
	return raw, true
}
