package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"headnode/protocol"
)

// Tests for alerts (M15, D-80). The looking is driven by hand: evaluate takes the time it
// should act at, so a test jumps ten minutes ahead instead of waiting for them.

// ------------------------------------------------------------- helpers

// sendHeartbeat sends a heartbeat as a host and waits until the server has it.
func sendHeartbeat(t *testing.T, w *permWorld, host string, conn *websocket.Conn, hb protocol.Heartbeat) {
	t.Helper()
	sendMessage(t, conn, protocol.TypeHeartbeat, hb)
	waitFor(t, "the heartbeat of "+host, func() bool {
		_, got := w.s.agents.status(w.hosts[host])
		return got != nil && got.DiskUsed == hb.DiskUsed && got.MemUsed == hb.MemUsed
	})
}

func diskAt(percent uint64) protocol.Heartbeat {
	return protocol.Heartbeat{DiskUsed: percent, DiskTotal: 100, MemUsed: 10, MemTotal: 100}
}

func memoryAt(percent uint64) protocol.Heartbeat {
	return protocol.Heartbeat{DiskUsed: 10, DiskTotal: 100, MemUsed: percent, MemTotal: 100}
}

func openAlerts(t *testing.T, w *permWorld) []alertRow {
	t.Helper()
	rows, err := w.s.loadAlerts(`WHERE resolved_at IS NULL ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// wantOneOpen checks that exactly one alert is open and has this rule and host.
func wantOneOpen(t *testing.T, w *permWorld, rule, host string) alertRow {
	t.Helper()
	open := openAlerts(t, w)
	if len(open) != 1 || open[0].Rule != rule || open[0].AgentID != w.hosts[host] {
		t.Fatalf("open alerts = %+v, want exactly one %s on %s", open, rule, host)
	}
	return open[0]
}

func wantNoneOpen(t *testing.T, w *permWorld) {
	t.Helper()
	if open := openAlerts(t, w); len(open) != 0 {
		t.Fatalf("open alerts = %+v, want none", open)
	}
}

// sentMessage is what a test notifier was asked to send.
type sentMessage struct {
	rule     string
	host     string
	resolved bool
}

func recordSent(w *permWorld) *[]sentMessage {
	var sent []sentMessage
	w.s.alerts.notify = func(a alertRow, resolved bool) bool {
		sent = append(sent, sentMessage{a.Rule, a.AgentID, resolved})
		return true
	}
	return &sent
}

// ------------------------------------------------------------- the rules

func TestDiskFullOpensOnceAndResolvesByItself(t *testing.T) {
	w := newPermWorld(t)
	web := connectAgentAs(t, w, "web-01", validHello())
	now := time.Now()

	sendHeartbeat(t, w, "web-01", web, diskAt(89))
	w.s.alerts.evaluate(now)
	wantNoneOpen(t, w) // 90% is the line

	sendHeartbeat(t, w, "web-01", web, diskAt(95))
	w.s.alerts.evaluate(now.Add(30 * time.Second))
	w.s.alerts.evaluate(now.Add(time.Minute)) // a second look must not make a second alert
	a := wantOneOpen(t, w, ruleDiskFull, "web-01")
	if a.Severity != severityCritical || !strings.Contains(a.Detail, "95%") {
		t.Errorf("alert = %+v, want critical with the value in the detail", a)
	}

	sendHeartbeat(t, w, "web-01", web, diskAt(50))
	w.s.alerts.evaluate(now.Add(2 * time.Minute))
	wantNoneOpen(t, w)
	got, ok, err := w.s.loadAlert(a.ID)
	if err != nil || !ok || !got.ResolvedAt.Valid {
		t.Errorf("the alert after the disk was freed: %+v (found %v, err %v), want it resolved", got, ok, err)
	}

	// Full again: a new alert, not the old one reopened.
	sendHeartbeat(t, w, "web-01", web, diskAt(96))
	w.s.alerts.evaluate(now.Add(3 * time.Minute))
	if again := wantOneOpen(t, w, ruleDiskFull, "web-01"); again.ID == a.ID {
		t.Error("the resolved alert was reopened")
	}
}

func TestMemoryFullNeedsToStayFull(t *testing.T) {
	w := newPermWorld(t)
	web := connectAgentAs(t, w, "web-01", validHello())
	now := time.Now()

	sendHeartbeat(t, w, "web-01", web, memoryAt(99))
	w.s.alerts.evaluate(now)
	w.s.alerts.evaluate(now.Add(9 * time.Minute))
	wantNoneOpen(t, w) // a build or a backup fills memory for a while: that is not an alert

	w.s.alerts.evaluate(now.Add(11 * time.Minute))
	if a := wantOneOpen(t, w, ruleMemoryFull, "web-01"); a.Severity != severityWarning {
		t.Errorf("severity = %q, want warning", a.Severity)
	}

	// It drops: resolved, and the clock starts again the next time it is full.
	sendHeartbeat(t, w, "web-01", web, memoryAt(40))
	w.s.alerts.evaluate(now.Add(12 * time.Minute))
	wantNoneOpen(t, w)
	sendHeartbeat(t, w, "web-01", web, memoryAt(99))
	w.s.alerts.evaluate(now.Add(13 * time.Minute))
	w.s.alerts.evaluate(now.Add(20 * time.Minute)) // 7 minutes since it filled again
	wantNoneOpen(t, w)
}

func TestHostOfflineAfterTheDelay(t *testing.T) {
	w := newPermWorld(t)
	w.s.started = time.Now().Add(-time.Hour)
	now := time.Now()
	lab := w.hosts["lab-01"]

	mustExec(t, w.s.db, `UPDATE agents SET last_seen_at = ? WHERE id = ?`, now.Add(-3*time.Minute).Unix(), lab)
	w.s.alerts.evaluate(now)
	wantNoneOpen(t, w) // a reboot is shorter than this; web-01 and orphan never connected: nothing to be offline from

	mustExec(t, w.s.db, `UPDATE agents SET last_seen_at = ? WHERE id = ?`, now.Add(-10*time.Minute).Unix(), lab)
	w.s.alerts.evaluate(now)
	if a := wantOneOpen(t, w, ruleHostOffline, "lab-01"); a.Severity != severityCritical {
		t.Errorf("severity = %q, want critical", a.Severity)
	}

	connectAgentAs(t, w, "lab-01", validHello())
	w.s.alerts.evaluate(now)
	wantNoneOpen(t, w) // back: resolved by itself
}

// After a restart of the server every host is offline for a moment. That is the server's
// doing, so the clock for "offline" starts when the server did.
func TestHostOfflineIsMeasuredFromTheServersStart(t *testing.T) {
	w := newPermWorld(t)
	now := time.Now()
	w.s.started = now
	mustExec(t, w.s.db, `UPDATE agents SET last_seen_at = ? WHERE id = ?`, now.Add(-time.Hour).Unix(), w.hosts["lab-01"])

	w.s.alerts.evaluate(now.Add(time.Minute))
	wantNoneOpen(t, w)
	w.s.alerts.evaluate(now.Add(6 * time.Minute))
	wantOneOpen(t, w, ruleHostOffline, "lab-01")
}

// With no heartbeat there is no answer about the disk, which is not "all is well".
func TestAMetricAlertSurvivesTheHostGoingOffline(t *testing.T) {
	w := newPermWorld(t)
	web := connectAgentAs(t, w, "web-01", validHello())
	now := time.Now()
	sendHeartbeat(t, w, "web-01", web, diskAt(95))
	w.s.alerts.evaluate(now)
	wantOneOpen(t, w, ruleDiskFull, "web-01")

	web.CloseNow()
	waitFor(t, "web-01 to be offline", func() bool { online, _ := w.s.agents.status(w.hosts["web-01"]); return !online })
	w.s.alerts.evaluate(now.Add(time.Minute))
	wantOneOpen(t, w, ruleDiskFull, "web-01") // still there, and not yet offline for long enough

	w.s.alerts.evaluate(now.Add(10 * time.Minute))
	open := openAlerts(t, w)
	if len(open) != 2 {
		t.Fatalf("open alerts = %+v, want the disk alert and host offline", open)
	}
}

func TestTunnelDownWhenItIsNotActive(t *testing.T) {
	w, _, _ := newTunnelWorld(t) // the tunnel manager does not run: the tunnel stays "starting"
	code, made := createTunnel(t, w, "alice", tunnelBody(w, 15001))
	if code != http.StatusCreated {
		t.Fatalf("create tunnel: status %d", code)
	}
	now := time.Now()

	w.s.alerts.evaluate(now)
	w.s.alerts.evaluate(now.Add(4 * time.Minute))
	wantNoneOpen(t, w)

	w.s.alerts.evaluate(now.Add(6 * time.Minute))
	a := wantOneOpen(t, w, ruleTunnelDown, "web-01")
	if a.Subject != strconv.FormatInt(made.ID, 10) || !strings.Contains(a.Detail, "db-01") {
		t.Errorf("alert = %+v, want the tunnel's id as the subject and its ends in the detail", a)
	}

	// Deleted: nothing is down any more.
	mustExec(t, w.s.db, `DELETE FROM tunnels WHERE id = ?`, made.ID)
	w.s.alerts.evaluate(now.Add(7 * time.Minute))
	wantNoneOpen(t, w)
}

// A tunnel that waits for a host that is offline is that host's alert, not a second one.
func TestTunnelWaitingForAnOfflineHostIsNotAlerted(t *testing.T) {
	w, _, db := newTunnelWorld(t)
	if code, _ := createTunnel(t, w, "alice", tunnelBody(w, 15001)); code != http.StatusCreated {
		t.Fatalf("create tunnel: status %d", code)
	}
	db.CloseNow()
	waitFor(t, "db-01 to be offline", func() bool { online, _ := w.s.agents.status(w.hosts["db-01"]); return !online })
	now := time.Now()
	w.s.alerts.evaluate(now)
	w.s.alerts.evaluate(now.Add(10 * time.Minute))
	for _, a := range openAlerts(t, w) {
		if a.Rule == ruleTunnelDown {
			t.Errorf("tunnel_down opened for a tunnel that waits for an offline host: %+v", a)
		}
	}
}

func TestStoppedAndExpiredTunnelsAreNotDown(t *testing.T) {
	w, _, _ := newTunnelWorld(t)
	_, stopped := createTunnel(t, w, "alice", tunnelBody(w, 15001))
	_, expired := createTunnel(t, w, "alice", tunnelBody(w, 15002))
	mustExec(t, w.s.db, `UPDATE tunnels SET state = ? WHERE id = ?`, tunnelStoppedAtHost, stopped.ID)
	mustExec(t, w.s.db, `UPDATE tunnels SET expires_at = ? WHERE id = ?`, time.Now().Add(-time.Minute).Unix(), expired.ID)
	now := time.Now()
	w.s.alerts.evaluate(now)
	w.s.alerts.evaluate(now.Add(10 * time.Minute))
	wantNoneOpen(t, w)
}

func TestAgentOutdatedIsInfoAndNeverSent(t *testing.T) {
	w := newPermWorld(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "VERSION"), []byte("0.14.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.s.UseAgentDir(dir)
	mustExec(t, w.s.db, `UPDATE agents SET version = '0.13.0' WHERE id = ?`, w.hosts["web-01"])
	mustExec(t, w.s.db, `UPDATE agents SET version = '0.14.0' WHERE id = ?`, w.hosts["lab-01"])
	sent := recordSent(w)

	w.s.alerts.evaluate(time.Now())
	a := wantOneOpen(t, w, ruleAgentOutdated, "web-01")
	if a.Severity != severityInfo || !strings.Contains(a.Detail, "0.14.0") {
		t.Errorf("alert = %+v, want an info alert that names the newest version", a)
	}
	if len(*sent) != 0 {
		t.Errorf("an info alert was sent: %+v", *sent)
	}

	mustExec(t, w.s.db, `UPDATE agents SET version = '0.14.0' WHERE id = ?`, w.hosts["web-01"])
	w.s.alerts.evaluate(time.Now())
	wantNoneOpen(t, w) // updated: resolved
}

func TestAlertsOfADeletedHostResolve(t *testing.T) {
	w := newPermWorld(t)
	mustExec(t, w.s.db, `INSERT INTO alerts (rule, agent_id, subject, severity, opened_at) VALUES (?, 'gone', '', 'critical', ?)`, ruleHostOffline, time.Now().Unix())
	w.s.alerts.evaluate(time.Now())
	wantNoneOpen(t, w)
}

func TestSettingsMoveTheLines(t *testing.T) {
	w := newPermWorld(t)
	web := connectAgentAs(t, w, "web-01", validHello())
	sendHeartbeat(t, w, "web-01", web, diskAt(95))
	if err := w.s.saveAlertSettings(alertSettings{OfflineMinutes: 5, DiskPercent: 99, MemoryPercent: 95, MemoryMinutes: 10, TunnelMinutes: 5}); err != nil {
		t.Fatal(err)
	}
	w.s.alerts.evaluate(time.Now())
	wantNoneOpen(t, w)
}

func TestOldResolvedAlertsAreForgotten(t *testing.T) {
	w := newPermWorld(t)
	now := time.Now()
	for age, days := range map[string]int{"old": 8, "recent": 1} {
		mustExec(t, w.s.db, `INSERT INTO alerts (rule, agent_id, subject, severity, detail, opened_at, resolved_at) VALUES (?, ?, '', 'critical', ?, ?, ?)`,
			ruleDiskFull, w.hosts["web-01"], age, now.Add(-time.Duration(days)*24*time.Hour-time.Hour).Unix(), now.Add(-time.Duration(days)*24*time.Hour).Unix())
	}
	w.s.alerts.evaluate(now)
	rows, err := w.s.loadAlerts(`ORDER BY id`)
	if err != nil || len(rows) != 1 || rows[0].Detail != "recent" {
		t.Errorf("alerts after the clean-up = %+v (err %v), want only the one from yesterday", rows, err)
	}
}

// ------------------------------------------------------------- what is sent

func TestOpenedAndResolvedAreSentOnce(t *testing.T) {
	w := newPermWorld(t)
	web := connectAgentAs(t, w, "web-01", validHello())
	sent := recordSent(w)
	now := time.Now()

	sendHeartbeat(t, w, "web-01", web, diskAt(95))
	w.s.alerts.evaluate(now)
	w.s.alerts.evaluate(now.Add(30 * time.Second))
	want := sentMessage{ruleDiskFull, w.hosts["web-01"], false}
	if len(*sent) != 1 || (*sent)[0] != want {
		t.Fatalf("sent = %+v, want exactly %+v", *sent, want)
	}

	sendHeartbeat(t, w, "web-01", web, diskAt(10))
	w.s.alerts.evaluate(now.Add(time.Minute))
	if len(*sent) != 2 || !(*sent)[1].resolved {
		t.Errorf("sent = %+v, want a second message that says it resolved", *sent)
	}
}

func TestAnAckedAlertIsNotSent(t *testing.T) {
	w := newPermWorld(t)
	web := connectAgentAs(t, w, "web-01", validHello())
	sendHeartbeat(t, w, "web-01", web, diskAt(95))
	now := time.Now()
	w.s.alerts.evaluate(now) // nobody to send to yet (no notifier): the alert is open and unsent
	a := wantOneOpen(t, w, ruleDiskFull, "web-01")

	if code := sendJSON(t, w.clients["alice"], w.srv, "POST", "/api/alerts/"+strconv.FormatInt(a.ID, 10)+"/ack", nil, nil); code != http.StatusOK {
		t.Fatalf("ack: status %d", code)
	}
	sent := recordSent(w)
	w.s.alerts.evaluate(now.Add(time.Minute))
	if len(*sent) != 0 {
		t.Errorf("an acked alert was sent: %+v", *sent)
	}
	sendHeartbeat(t, w, "web-01", web, diskAt(10))
	w.s.alerts.evaluate(now.Add(2 * time.Minute))
	if len(*sent) != 0 {
		t.Errorf("the resolving of an acked alert was sent: %+v", *sent)
	}
	wantNoneOpen(t, w) // but it did resolve
}

func TestAMutedHostIsNotSentUntilTheMuteEnds(t *testing.T) {
	w := newPermWorld(t)
	web := connectAgentAs(t, w, "web-01", validHello())
	sent := recordSent(w)
	if code := sendJSON(t, w.clients["alice"], w.srv, "PUT", "/api/hosts/"+w.hosts["web-01"]+"/mute", map[string]any{"hours": 1}, nil); code != http.StatusOK {
		t.Fatalf("mute: status %d", code)
	}
	now := time.Now()

	sendHeartbeat(t, w, "web-01", web, diskAt(95))
	w.s.alerts.evaluate(now)
	wantOneOpen(t, w, ruleDiskFull, "web-01") // recorded
	if len(*sent) != 0 {
		t.Fatalf("sent while muted: %+v", *sent)
	}

	// The mute ends and the disk is still full: now it is worth saying.
	w.s.alerts.evaluate(now.Add(2 * time.Hour))
	if len(*sent) != 1 || (*sent)[0].resolved {
		t.Errorf("sent = %+v, want the one message that was held back", *sent)
	}
}

func TestResolvingIsNotSentForAnAlertNobodyWasTold(t *testing.T) {
	w := newPermWorld(t)
	web := connectAgentAs(t, w, "web-01", validHello())
	sendHeartbeat(t, w, "web-01", web, diskAt(95))
	now := time.Now()
	w.s.alerts.evaluate(now) // no notifier: not sent
	sent := recordSent(w)
	sendHeartbeat(t, w, "web-01", web, diskAt(10))
	w.s.alerts.evaluate(now.Add(time.Minute))
	if len(*sent) != 0 {
		t.Errorf("sent = %+v, want nothing: nobody was told that it opened", *sent)
	}
}

// ------------------------------------------------------------- the routes

// worldWithTwoAlerts has a full disk on web-01 (Office) and lab-01 (Lab) offline.
func worldWithTwoAlerts(t *testing.T) *permWorld {
	t.Helper()
	w := newPermWorld(t)
	w.s.started = time.Now().Add(-time.Hour)
	web := connectAgentAs(t, w, "web-01", validHello())
	sendHeartbeat(t, w, "web-01", web, diskAt(95))
	mustExec(t, w.s.db, `UPDATE agents SET last_seen_at = ? WHERE id = ?`, time.Now().Add(-time.Hour).Unix(), w.hosts["lab-01"])
	w.s.alerts.evaluate(time.Now())
	if len(openAlerts(t, w)) != 2 {
		t.Fatalf("open alerts = %+v, want two", openAlerts(t, w))
	}
	return w
}

func alertsOf(t *testing.T, w *permWorld, who, query string) []alertView {
	t.Helper()
	var views []alertView
	if code := getJSON(t, w.clients[who], w.srv, "/api/alerts"+query, &views); code != http.StatusOK {
		t.Fatalf("%s: GET /api/alerts = %d, want 200", who, code)
	}
	return views
}

func TestAlertsAreSeenByWhoSeesTheHost(t *testing.T) {
	w := worldWithTwoAlerts(t)
	cases := map[string][]string{
		"root":  {"lab-01", "web-01"}, // an administrator sees everything
		"alice": {"web-01"},
		"bob":   {"web-01"}, // a viewer sees the host, so its alerts
		"carol": {"lab-01"},
		"dave":  {}, // in no group: sees no host, so no alert
	}
	for who, wantHosts := range cases {
		got := map[string]bool{}
		for _, v := range alertsOf(t, w, who, "") {
			got[v.HostName] = true
		}
		if len(got) != len(wantHosts) {
			t.Errorf("%s sees alerts of %v, want %v", who, got, wantHosts)
		}
		for _, h := range wantHosts {
			if !got[h] {
				t.Errorf("%s does not see the alert of %s", who, h)
			}
		}
	}
}

func TestListAlertsAllIncludesTheResolved(t *testing.T) {
	w := worldWithTwoAlerts(t)
	web := w.hosts["web-01"]
	mustExec(t, w.s.db, `UPDATE alerts SET resolved_at = ? WHERE agent_id = ?`, time.Now().Unix(), web)
	if got := alertsOf(t, w, "root", ""); len(got) != 1 || got[0].HostName != "lab-01" {
		t.Errorf("open alerts = %+v, want only lab-01's", got)
	}
	got := alertsOf(t, w, "root", "?all=1")
	if len(got) != 2 || got[0].ResolvedAt != nil || got[1].ResolvedAt == nil {
		t.Errorf("all alerts = %+v, want the open one first and then the resolved one", got)
	}
}

func TestAckAlert(t *testing.T) {
	w := worldWithTwoAlerts(t)
	web := alertsOf(t, w, "alice", "")[0]
	path := "/api/alerts/" + strconv.FormatInt(web.ID, 10) + "/ack"

	// Someone who does not see the host is told there is no such alert.
	if code := sendJSON(t, w.clients["carol"], w.srv, "POST", path, nil, nil); code != http.StatusNotFound {
		t.Errorf("carol: status = %d, want 404", code)
	}
	if code := sendJSON(t, w.clients["alice"], w.srv, "POST", "/api/alerts/9999/ack", nil, nil); code != http.StatusNotFound {
		t.Errorf("an alert that is not there: status = %d, want 404", code)
	}

	// A viewer may: anyone who sees the host may say "I know".
	var acked alertView
	if code := sendJSON(t, w.clients["bob"], w.srv, "POST", path, nil, &acked); code != http.StatusOK || acked.AckedBy != "bob" || acked.AckedAt == nil {
		t.Fatalf("bob: status = %d, view = %+v, want 200 acked by bob", code, acked)
	}
	// The first person stays on record.
	if code := sendJSON(t, w.clients["alice"], w.srv, "POST", path, nil, &acked); code != http.StatusOK || acked.AckedBy != "bob" {
		t.Errorf("alice after bob: status = %d, acked by %q, want 200 and bob", code, acked.AckedBy)
	}
	count := 0
	for _, r := range auditRows(t, w.s.db) {
		if r.Action == "alert_ack" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("%d alert_ack audit lines, want 1", count)
	}

	// It stays open (until the disk is freed) and is shown as acked.
	if got := alertsOf(t, w, "alice", ""); len(got) != 1 || got[0].AckedBy != "bob" {
		t.Errorf("alerts = %+v, want the same one, acked", got)
	}

	// A resolved alert cannot be acked.
	mustExec(t, w.s.db, `UPDATE alerts SET resolved_at = ? WHERE id = ?`, time.Now().Unix(), web.ID)
	if code := sendJSON(t, w.clients["alice"], w.srv, "POST", path, nil, nil); code != http.StatusConflict {
		t.Errorf("a resolved alert: status = %d, want 409", code)
	}
}

func TestMuteHost(t *testing.T) {
	w := worldWithTwoAlerts(t)
	path := "/api/hosts/" + w.hosts["web-01"] + "/mute"

	cases := []struct {
		who  string
		want int
		why  string
	}{
		{"bob", http.StatusForbidden, "a viewer may see the host but not mute it"},
		{"carol", http.StatusNotFound, "another group does not see the host"},
		{"dave", http.StatusNotFound, "a user without a group neither"},
		{"alice", http.StatusOK, "an operator of the host"},
		{"root", http.StatusOK, "an administrator"},
	}
	for _, c := range cases {
		if code := sendJSON(t, w.clients[c.who], w.srv, "PUT", path, map[string]any{"hours": 8}, nil); code != c.want {
			t.Errorf("%s: status = %d, want %d (%s)", c.who, code, c.want, c.why)
		}
	}
	for _, hours := range []int{0, 2, 48, -1} {
		if code := sendJSON(t, w.clients["alice"], w.srv, "PUT", path, map[string]any{"hours": hours}, nil); code != http.StatusBadRequest {
			t.Errorf("%d hours: status = %d, want 400", hours, code)
		}
	}

	// The alerts of the host say that it is muted, the others do not.
	for _, v := range alertsOf(t, w, "root", "") {
		if (v.HostName == "web-01") != (v.MutedUntil != nil) {
			t.Errorf("alert of %s: muted_until = %v", v.HostName, v.MutedUntil)
		}
	}

	if code := sendJSON(t, w.clients["bob"], w.srv, "DELETE", path, nil, nil); code != http.StatusForbidden {
		t.Errorf("bob unmuting: status = %d, want 403", code)
	}
	if code := sendJSON(t, w.clients["alice"], w.srv, "DELETE", path, nil, nil); code != http.StatusNoContent {
		t.Errorf("alice unmuting: status = %d, want 204", code)
	}
	if code := sendJSON(t, w.clients["alice"], w.srv, "DELETE", path, nil, nil); code != http.StatusNoContent {
		t.Errorf("unmuting twice: status = %d, want 204", code)
	}
	var mutes, unmutes int
	for _, r := range auditRows(t, w.s.db) {
		switch r.Action {
		case "host_mute":
			mutes++
		case "host_unmute":
			unmutes++
		}
	}
	if mutes != 2 || unmutes != 1 {
		t.Errorf("audit lines: %d host_mute (want 2), %d host_unmute (want 1: the second was a no-op)", mutes, unmutes)
	}
}

func TestAlertSettingsRoutes(t *testing.T) {
	w := newPermWorld(t)

	if code := getJSON(t, w.clients["alice"], w.srv, "/api/settings/alerts", nil); code != http.StatusForbidden {
		t.Errorf("alice reading the settings: status = %d, want 403", code)
	}
	if code := sendJSON(t, w.clients["alice"], w.srv, "PUT", "/api/settings/alerts", defaultAlertSettings, nil); code != http.StatusForbidden {
		t.Errorf("alice saving the settings: status = %d, want 403", code)
	}

	var got alertSettings
	if code := getJSON(t, w.clients["root"], w.srv, "/api/settings/alerts", &got); code != http.StatusOK || got != defaultAlertSettings {
		t.Errorf("default settings: status %d, %+v, want %+v", code, got, defaultAlertSettings)
	}

	bad := []map[string]any{
		{"offline_minutes": 0, "disk_percent": 90, "memory_percent": 95, "memory_minutes": 10, "tunnel_minutes": 5},
		{"offline_minutes": 5, "disk_percent": 101, "memory_percent": 95, "memory_minutes": 10, "tunnel_minutes": 5},
		{"offline_minutes": 5, "disk_percent": 90, "memory_percent": 95, "memory_minutes": 5000, "tunnel_minutes": 5},
		{"offline_minutes": 5, "disk_percent": 90, "memory_percent": 95, "memory_minutes": 10}, // a missing field is not a quiet 0
	}
	for _, body := range bad {
		if code := sendJSON(t, w.clients["root"], w.srv, "PUT", "/api/settings/alerts", body, nil); code != http.StatusBadRequest {
			t.Errorf("%v: status = %d, want 400", body, code)
		}
	}

	want := alertSettings{OfflineMinutes: 15, DiskPercent: 80, MemoryPercent: 90, MemoryMinutes: 30, TunnelMinutes: 10}
	if code := sendJSON(t, w.clients["root"], w.srv, "PUT", "/api/settings/alerts", want, &got); code != http.StatusOK || got != want {
		t.Fatalf("saving: status %d, %+v", code, got)
	}
	if code := getJSON(t, w.clients["root"], w.srv, "/api/settings/alerts", &got); code != http.StatusOK || got != want {
		t.Errorf("after saving: status %d, %+v, want %+v", code, got, want)
	}
	if !hasAudit(t, w.s, "alert_settings") {
		t.Error("no alert_settings line in the audit log")
	}
}

// The rules and the thresholds are the whole of what can be said: a nonsense stored value
// falls back to the defaults and does not stop the alerts.
func TestUnusableStoredSettingsFallBack(t *testing.T) {
	w := newPermWorld(t)
	mustExec(t, w.s.db, `INSERT INTO settings (key, value) VALUES ('alerts', '{"disk_percent": 0}')`)
	if got := w.s.loadAlertSettings(); got != defaultAlertSettings {
		t.Errorf("settings = %+v, want the defaults", got)
	}
}
