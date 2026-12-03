package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"headnode/protocol"
)

// Alerts (M15, D-80). The server decides, from what it already knows (the control
// connections, the heartbeats, the stored tunnels), whether something is wrong with a host,
// and keeps one row in `alerts` for as long as it is. Nothing here is asked of the agents.
//
// One goroutine looks at everything every 30 seconds (evaluate), like the tunnel manager
// does (D-84): it works out what is wrong right now, and then makes the table match. An
// alert is never closed by hand; it resolves when the condition is gone.

const (
	ruleHostOffline   = "host_offline"
	ruleDiskFull      = "disk_full"
	ruleMemoryFull    = "memory_full"
	ruleTunnelDown    = "tunnel_down"
	ruleAgentOutdated = "agent_outdated"
	ruleServiceDown   = "service_down" // a watched systemd service is not active (M16, D-82)
)

// serviceDownAfter is how long a watched service must be not active before it is an alert. It is
// not an admin's setting: a minute rides out a restart, and the rule is meant to be quick (D-82).
const serviceDownAfter = time.Minute

const (
	severityCritical = "critical"
	severityWarning  = "warning"
	severityInfo     = "info" // shown, never sent
)

// alertKeep is how long a resolved alert stays visible (and in the table).
const alertKeep = 7 * 24 * time.Hour

// ------------------------------------------------------------------ settings

// alertSettings are the thresholds an administrator may change (Settings). The rules
// themselves are fixed in this file: nobody writes rules (D-80).
type alertSettings struct {
	OfflineMinutes int `json:"offline_minutes"` // host offline: no control connection for this long
	DiskPercent    int `json:"disk_percent"`    // disk full: the system disk is at least this full
	MemoryPercent  int `json:"memory_percent"`  // memory full: at least this full ...
	MemoryMinutes  int `json:"memory_minutes"`  // ... for this long
	TunnelMinutes  int `json:"tunnel_minutes"`  // tunnel down: an enabled tunnel is not active for this long
}

var defaultAlertSettings = alertSettings{OfflineMinutes: 5, DiskPercent: 90, MemoryPercent: 95, MemoryMinutes: 10, TunnelMinutes: 5}

// check says what is wrong with the settings, or "" when they are fine. A day is the longest
// wait: a rule that needs more than that would not be an alert any more.
func (a alertSettings) check() string {
	for name, v := range map[string]struct{ value, max int }{
		"offline_minutes": {a.OfflineMinutes, 1440},
		"disk_percent":    {a.DiskPercent, 100},
		"memory_percent":  {a.MemoryPercent, 100},
		"memory_minutes":  {a.MemoryMinutes, 1440},
		"tunnel_minutes":  {a.TunnelMinutes, 1440},
	} {
		if v.value < 1 || v.value > v.max {
			return fmt.Sprintf("%s must be a number from 1 to %d", name, v.max)
		}
	}
	return ""
}

const settingsAlertsKey = "alerts"

// loadAlertSettings reads the thresholds, or the defaults when none were saved. A stored
// value that cannot be read, or is out of range, is not worth stopping the alerts for: the
// defaults apply and the log says why.
func (s *Server) loadAlertSettings() alertSettings {
	var raw string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, settingsAlertsKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return defaultAlertSettings
	}
	if err != nil {
		slog.Error("read alert settings", "err", err)
		return defaultAlertSettings
	}
	a := defaultAlertSettings // a field the stored value lacks keeps its default
	if err := json.Unmarshal([]byte(raw), &a); err != nil || a.check() != "" {
		slog.Error("stored alert settings are not usable, using the defaults", "err", err)
		return defaultAlertSettings
	}
	return a
}

func (s *Server) saveAlertSettings(a alertSettings) error {
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		settingsAlertsKey, string(raw))
	return err
}

// ---------------------------------------------------------------------- rows

// alertRow is a row of the alerts table.
type alertRow struct {
	ID         int64
	Rule       string
	AgentID    string
	Subject    string // what the rule is about on that host: a tunnel's id, "" for the host itself
	Severity   string
	Detail     string
	OpenedAt   int64
	ResolvedAt sql.NullInt64
	AckedBy    sql.NullInt64
	AckedAt    sql.NullInt64
	Notified   bool // the "opened" message went out
}

const alertColumns = `id, rule, agent_id, subject, severity, detail, opened_at, resolved_at, acked_by, acked_at, notified`

func scanAlert(rows interface{ Scan(...any) error }) (alertRow, error) {
	var a alertRow
	var notified int
	err := rows.Scan(&a.ID, &a.Rule, &a.AgentID, &a.Subject, &a.Severity, &a.Detail, &a.OpenedAt, &a.ResolvedAt, &a.AckedBy, &a.AckedAt, &notified)
	a.Notified = notified == 1
	return a, err
}

// loadAlerts reads alerts; tail is a fixed fragment written in this package (a WHERE and an
// ORDER BY), never input. It reads every row and closes the cursor before it returns: the
// database has one connection (see loadTunnels).
func (s *Server) loadAlerts(tail string, args ...any) ([]alertRow, error) {
	rows, err := s.db.Query(`SELECT `+alertColumns+` FROM alerts `+tail, args...)
	if err != nil {
		return nil, fmt.Errorf("query alerts: %w", err)
	}
	defer rows.Close()
	var out []alertRow
	for rows.Next() {
		a, err := scanAlert(rows)
		if err != nil {
			return nil, fmt.Errorf("scan alert: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Server) loadAlert(id int64) (a alertRow, ok bool, err error) {
	a, err = scanAlert(s.db.QueryRow(`SELECT `+alertColumns+` FROM alerts WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return alertRow{}, false, nil
	}
	return a, err == nil, err
}

// ----------------------------------------------------------------- mutes

// activeMutes is every host that is muted at `now`, with when the mute ends.
func (s *Server) activeMutes(now time.Time) (map[string]time.Time, error) {
	rows, err := s.db.Query(`SELECT agent_id, until FROM host_mutes WHERE until > ?`, now.Unix())
	if err != nil {
		return nil, fmt.Errorf("query mutes: %w", err)
	}
	defer rows.Close()
	out := map[string]time.Time{}
	for rows.Next() {
		var id string
		var until int64
		if err := rows.Scan(&id, &until); err != nil {
			return nil, fmt.Errorf("scan mute: %w", err)
		}
		out[id] = time.Unix(until, 0)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- the manager

type alertManager struct {
	s    *Server
	tick time.Duration // a field so that a test can use a short one

	// notify tells people that an alert opened (resolved false) or resolved (true). It is set
	// by UseDataDir to the Telegram queue, before the looking starts, and is nil without it.
	// It is called from the looking goroutine, so it must return quickly: a sender that talks
	// to the network queues the message instead of waiting for it. It answers whether it took
	// the message: false (no bot token yet, a full queue) leaves the alert unsent, so it is
	// offered again at the next look, which is how an alert that opened before the token was
	// set still gets sent.
	notify func(a alertRow, resolved bool) bool

	mu    sync.Mutex           // one look at a time (a test may call evaluate while the loop runs)
	since map[string]time.Time // when a condition that must last began: "mem:<host>", "tun:<id>"
}

func newAlertManager(s *Server) *alertManager {
	return &alertManager{s: s, tick: 30 * time.Second, since: map[string]time.Time{}}
}

// RunAlerts looks at every host every 30 seconds until ctx ends. The server starts it once.
func (s *Server) RunAlerts(ctx context.Context) {
	ticker := time.NewTicker(s.alerts.tick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.alerts.evaluate(time.Now())
		}
	}
}

type alertKey struct{ rule, agentID, subject string }

type finding struct{ severity, detail string }

// metricRule says whether a rule is decided from the heartbeat: with no heartbeat there is no
// answer, which is not the same as "all is well".
func metricRule(rule string) bool { return rule == ruleDiskFull || rule == ruleMemoryFull }

// percentAtLeast says whether used is at least pct percent of total, in whole numbers.
func percentAtLeast(used, total uint64, pct int) bool {
	return total > 0 && used*100 >= total*uint64(pct)
}

// evaluate is one look: what is wrong at `now`, the table made to match, and the messages for
// what changed. An error in the middle only skips this look; the next one starts again from
// the truth.
func (m *alertManager) evaluate(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.s
	cfg := s.loadAlertSettings()

	want, unknown, err := m.look(now, cfg)
	if err != nil {
		slog.Error("alerts: look at the hosts", "err", err)
		return
	}
	open, err := s.loadAlerts(`WHERE resolved_at IS NULL`)
	if err != nil {
		slog.Error("alerts: load the open alerts", "err", err)
		return
	}

	// Open what is new, and keep the detail of what stays up to date.
	openByKey := map[alertKey]alertRow{}
	for _, a := range open {
		openByKey[alertKey{a.Rule, a.AgentID, a.Subject}] = a
	}
	for k, f := range want {
		if a, ok := openByKey[k]; ok {
			if a.Detail != f.detail {
				if _, err := s.db.Exec(`UPDATE alerts SET detail = ? WHERE id = ?`, f.detail, a.ID); err != nil {
					slog.Error("alerts: update detail", "err", err)
				}
			}
			continue
		}
		if _, err := s.db.Exec(
			`INSERT INTO alerts (rule, agent_id, subject, severity, detail, opened_at) VALUES (?, ?, ?, ?, ?, ?)`,
			k.rule, k.agentID, k.subject, f.severity, f.detail, now.Unix()); err != nil {
			slog.Error("alerts: open", "rule", k.rule, "err", err)
		}
	}
	// Resolve what is gone. A metric alert of a host that has no heartbeat now stays as it is.
	var resolved []alertRow
	for _, a := range open {
		if _, still := want[alertKey{a.Rule, a.AgentID, a.Subject}]; still {
			continue
		}
		if metricRule(a.Rule) && unknown[a.AgentID] {
			continue
		}
		// A watched service of a host that cannot say, or one the host did not report on this
		// time, stays as it is too (D-82).
		if a.Rule == ruleServiceDown && (unknown[a.AgentID] || unknown[a.AgentID+"/"+a.Subject]) {
			continue
		}
		if _, err := s.db.Exec(`UPDATE alerts SET resolved_at = ? WHERE id = ?`, now.Unix(), a.ID); err != nil {
			slog.Error("alerts: resolve", "id", a.ID, "err", err)
			continue
		}
		resolved = append(resolved, a)
	}

	// Housekeeping: old resolved alerts and ended mutes are not worth keeping.
	s.db.Exec(`DELETE FROM alerts WHERE resolved_at IS NOT NULL AND resolved_at < ?`, now.Add(-alertKeep).Unix())
	s.db.Exec(`DELETE FROM host_mutes WHERE until <= ?`, now.Unix())

	m.dispatch(now, resolved)
}

// look works out what is wrong right now. unknown is the hosts whose heartbeat is not there to
// ask (offline, or just connected), for which a metric rule has no answer.
func (m *alertManager) look(now time.Time, cfg alertSettings) (want map[alertKey]finding, unknown map[string]bool, err error) {
	s := m.s
	want = map[alertKey]finding{}
	unknown = map[string]bool{}

	type hostRow struct {
		id, version string
		lastSeen    int64
	}
	var hosts []hostRow
	rows, err := s.db.Query(`SELECT id, version, COALESCE(last_seen_at, 0) FROM agents`)
	if err != nil {
		return nil, nil, fmt.Errorf("query hosts: %w", err)
	}
	for rows.Next() {
		var h hostRow
		if err := rows.Scan(&h.id, &h.version, &h.lastSeen); err != nil {
			rows.Close()
			return nil, nil, fmt.Errorf("scan host: %w", err)
		}
		hosts = append(hosts, h)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	rows.Close()

	watchedBy, err := s.allWatched()
	if err != nil {
		return nil, nil, fmt.Errorf("read the watched services: %w", err)
	}

	latest := s.latestAgentVersion()
	seen := map[string]bool{}
	for _, h := range hosts {
		seen["mem:"+h.id] = true
		online, hb := s.agents.status(h.id)

		if latest != "" {
			if _, ok := protocol.ParseVersion(h.version); ok && protocol.VersionOlder(h.version, latest) {
				want[alertKey{ruleAgentOutdated, h.id, ""}] = finding{severityInfo, h.version + ", the newest is " + latest}
			}
		}

		if !online {
			unknown[h.id] = true
			delete(m.since, "mem:"+h.id)
			// A host that never connected has nothing to be offline from. The server's own start
			// counts as the last time it was seen: after a restart every host is offline for a
			// moment, and that is not their fault.
			if h.lastSeen == 0 {
				continue
			}
			ref := time.Unix(h.lastSeen, 0)
			if ref.Before(s.started) {
				ref = s.started
			}
			if now.Sub(ref) >= time.Duration(cfg.OfflineMinutes)*time.Minute {
				want[alertKey{ruleHostOffline, h.id, ""}] = finding{severityCritical,
					"no connection since " + time.Unix(h.lastSeen, 0).UTC().Format("2006-01-02 15:04 UTC")}
			}
			continue
		}
		if hb == nil {
			unknown[h.id] = true // connected, and has not said anything yet
			continue
		}

		if percentAtLeast(hb.DiskUsed, hb.DiskTotal, cfg.DiskPercent) {
			want[alertKey{ruleDiskFull, h.id, ""}] = finding{severityCritical,
				fmt.Sprintf("the system disk is %d%% full", hb.DiskUsed*100/hb.DiskTotal)}
		}

		// Memory is full only when it stays full: a build or a backup fills it for a minute.
		if percentAtLeast(hb.MemUsed, hb.MemTotal, cfg.MemoryPercent) {
			began, ok := m.since["mem:"+h.id]
			if !ok {
				began = now
				m.since["mem:"+h.id] = now
			}
			if now.Sub(began) >= time.Duration(cfg.MemoryMinutes)*time.Minute {
				want[alertKey{ruleMemoryFull, h.id, ""}] = finding{severityWarning,
					fmt.Sprintf("memory is %d%% full", hb.MemUsed*100/hb.MemTotal)}
			}
		} else {
			delete(m.since, "mem:"+h.id)
		}

		// A watched service is down when it is not active for a whole minute (D-82). A unit the
		// heartbeat does not mention is unknown, not down: the agent did not read the states, or
		// has not yet heard that the unit was added, and one failed look must not open an alert.
		states := s.agents.units(h.id)
		for _, unit := range watchedBy[h.id] {
			key := "svc:" + h.id + "/" + unit
			seen[key] = true
			state, known := states[unit]
			if !known {
				unknown[h.id+"/"+unit] = true
				continue
			}
			if state == "active" {
				delete(m.since, key)
				continue
			}
			began, ok := m.since[key]
			if !ok {
				began = now
				m.since[key] = now
			}
			if now.Sub(began) >= serviceDownAfter {
				want[alertKey{ruleServiceDown, h.id, unit}] = finding{severityWarning, unit + " is " + state}
			}
		}
	}

	// A tunnel is down when it should be up, both of its hosts are here, and it still is not
	// active after a while: it says why (D-84), for instance that the port is in use. One that
	// waits for a host that is offline is not listed: that host's own alert says so.
	tunnels, err := s.loadTunnels("")
	if err != nil {
		return nil, nil, err
	}
	for _, t := range tunnels {
		key := "tun:" + strconv.FormatInt(t.ID, 10)
		seen[key] = true
		down := false
		if t.State == tunnelEnabled && !t.expired(now) && s.tunnelWaitingFor(t) == "" {
			status, text, _, _ := s.tunnels.status(t)
			down = status != "active"
			if down {
				began, ok := m.since[key]
				if !ok {
					began = now
					m.since[key] = now
				}
				if now.Sub(began) >= time.Duration(cfg.TunnelMinutes)*time.Minute {
					want[alertKey{ruleTunnelDown, t.SrcID, strconv.FormatInt(t.ID, 10)}] = finding{severityWarning,
						s.tunnelLabel(t) + ": " + text}
				}
			}
		}
		if !down {
			delete(m.since, key)
		}
	}
	// What was timed for a host or a tunnel that is gone must not stay in the map for ever.
	for key := range m.since {
		if !seen[key] {
			delete(m.since, key)
		}
	}
	return want, unknown, nil
}

// dispatch sends the messages that are due. An alert is sent when it is open, was not sent
// yet, is not acked, is not of the info kind and its host is not muted, so a mute that ends
// lets through what is still wrong, and an ack stops it for good. A resolved alert is sent
// only if its "opened" message was, and under the same two conditions.
func (m *alertManager) dispatch(now time.Time, resolved []alertRow) {
	if m.notify == nil {
		return
	}
	s := m.s
	muted, err := s.activeMutes(now)
	if err != nil {
		slog.Error("alerts: read the mutes", "err", err)
		return
	}
	pending, err := s.loadAlerts(`WHERE resolved_at IS NULL AND notified = 0 AND acked_at IS NULL AND severity != ?`, severityInfo)
	if err != nil {
		slog.Error("alerts: load what is to be sent", "err", err)
		return
	}
	for _, a := range pending {
		if _, isMuted := muted[a.AgentID]; isMuted {
			continue
		}
		if !m.notify(a, false) {
			continue
		}
		if _, err := s.db.Exec(`UPDATE alerts SET notified = 1 WHERE id = ?`, a.ID); err != nil {
			slog.Error("alerts: mark as sent", "id", a.ID, "err", err)
		}
	}
	for _, a := range resolved {
		if _, isMuted := muted[a.AgentID]; !a.Notified || a.AckedAt.Valid || isMuted {
			continue
		}
		m.notify(a, true)
	}
}
