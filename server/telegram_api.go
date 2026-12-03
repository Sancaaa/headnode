package server

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"time"
)

// The routes of Telegram (protocol.md §1, D-88). The bot token is written here and never read
// back: no answer, log line or audit line carries it, and it is not in the database (a 0600
// file in the data folder).

// A bot token as BotFather writes it: the bot's number, a colon, and a secret.
var botTokenRe = regexp.MustCompile(`^[0-9]{5,20}:[A-Za-z0-9_-]{20,64}$`)

type telegramSettingsView struct {
	Configured bool   `json:"configured"` // there is a bot token
	Bot        string `json:"bot"`        // the bot's username, "" until it is known
	PublicURL  string `json:"public_url"` // for the links in messages; "" = none
}

func (s *Server) telegramSettings() telegramSettingsView {
	return telegramSettingsView{
		Configured: s.telegram.currentToken() != "",
		Bot:        s.telegram.botName(),
		PublicURL:  s.publicURL(),
	}
}

// GET /api/settings/telegram (administrators)
func (s *Server) handleGetTelegramSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.telegramSettings())
}

// PUT /api/settings/telegram (administrators) {"token": "...", "public_url": "https://..."}.
// Each field is optional, but one is needed. A token is checked with Telegram before it is
// kept; an empty public_url removes the address.
func (s *Server) handlePutTelegramSettings(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	var req struct {
		Token     *string `json:"token"`
		PublicURL *string `json:"public_url"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.Token == nil && req.PublicURL == nil {
		writeError(w, http.StatusBadRequest, "token or public_url is required")
		return
	}

	// Everything is checked before anything is saved, so a bad second field does not leave the
	// first one half applied.
	var publicURL string
	if req.PublicURL != nil && *req.PublicURL != "" {
		clean, ok := cleanPublicURL(*req.PublicURL)
		if !ok {
			writeError(w, http.StatusBadRequest, "public_url must be an http:// or https:// address with a host and nothing after it")
			return
		}
		publicURL = clean
	}
	var bot string
	if req.Token != nil {
		if !botTokenRe.MatchString(*req.Token) {
			writeError(w, http.StatusBadRequest, "that does not look like a bot token (12345:ABC…, from BotFather)")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		name, err := s.telegram.learnBot(ctx, *req.Token)
		cancel()
		if err != nil {
			// err has no token in it (call strips it). Telegram's own words say what is wrong.
			writeError(w, http.StatusBadRequest, "Telegram did not accept this token: "+err.Error())
			return
		}
		bot = name
	}

	if req.Token != nil {
		if err := s.telegram.setToken(*req.Token, bot); err != nil {
			internalError(w, "save the Telegram token", err)
			return
		}
		s.telegram.kick()
		s.audit(u.ID, "", "telegram_token_set", "bot="+bot) // never the token
	}
	if req.PublicURL != nil {
		var err error
		if publicURL == "" {
			_, err = s.db.Exec(`DELETE FROM settings WHERE key = ?`, settingsPublicURLKey)
		} else {
			_, err = s.db.Exec(
				`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
				settingsPublicURLKey, publicURL)
		}
		if err != nil {
			internalError(w, "save the public address", err)
			return
		}
		s.audit(u.ID, "", "telegram_url_set", "url="+publicURL)
	}
	writeJSON(w, http.StatusOK, s.telegramSettings())
}

// DELETE /api/settings/telegram (administrators) → 204: no more messages. Who is linked stays
// linked, so putting a token back needs no one to link again.
func (s *Server) handleDeleteTelegramToken(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if s.telegram.currentToken() == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := s.telegram.clearToken(); err != nil {
		internalError(w, "remove the Telegram token", err)
		return
	}
	s.audit(u.ID, "", "telegram_token_clear", "")
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/settings/telegram/test (administrators): sends a message to the administrator's own
// linked chat, so that the whole road (token, link, Telegram) is tried. 409 says what is
// missing.
func (s *Server) handleTelegramTest(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	token := s.telegram.currentToken()
	if token == "" {
		writeError(w, http.StatusConflict, "there is no bot token yet")
		return
	}
	chat, linked, err := s.linkedChat(u.ID)
	if err != nil {
		internalError(w, "look up the linked chat", err)
		return
	}
	if !linked {
		writeError(w, http.StatusConflict, "link your own Telegram first (Profile → Telegram): the test goes to your chat")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := s.telegram.sendMessage(ctx, token, chat, "headnode: this is a test message. Alerts will arrive here."); err != nil {
		writeError(w, http.StatusBadGateway, "Telegram refused the message: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sent": true})
}

// GET /api/me/telegram: what the Profile card needs. `available` is false while there is no
// bot, and then there is nothing to connect.
func (s *Server) handleGetMyTelegram(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	_, linked, err := s.linkedChat(u.ID)
	if err != nil {
		internalError(w, "look up the linked chat", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"available": s.telegram.currentToken() != "",
		"linked":    linked,
		"bot":       s.telegram.botName(),
	})
}

// POST /api/me/telegram/link → {"url": "https://t.me/<bot>?start=<code>", "expires_at": …}. The
// person opens it and presses Start; the server sees `/start <code>` and links that chat to
// this account. The code works once and for ten minutes; asking again replaces it.
func (s *Server) handleLinkTelegram(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	bot, err := s.telegram.ensureBot(ctx)
	if err != nil {
		if s.telegram.currentToken() == "" {
			writeError(w, http.StatusConflict, "Telegram is not set up: ask an administrator to add the bot token in Settings")
			return
		}
		writeError(w, http.StatusBadGateway, "could not reach Telegram: "+err.Error())
		return
	}
	code, expires, err := s.newLinkCode(u.ID, time.Now())
	if err != nil {
		internalError(w, "make a link code", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"url":        fmt.Sprintf("https://t.me/%s?start=%s", bot, code),
		"expires_at": expires.UTC(),
	})
}

// DELETE /api/me/telegram → 204, also when nothing was linked.
func (s *Server) handleUnlinkTelegram(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	res, err := s.db.Exec(`DELETE FROM telegram_links WHERE user_id = ?`, u.ID)
	if err != nil {
		internalError(w, "unlink Telegram", err)
		return
	}
	s.db.Exec(`DELETE FROM telegram_codes WHERE user_id = ?`, u.ID) // a code still waiting goes too
	if n, _ := res.RowsAffected(); n == 1 {
		s.audit(u.ID, "", "telegram_unlink", "")
	}
	w.WriteHeader(http.StatusNoContent)
}
