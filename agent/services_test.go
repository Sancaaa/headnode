package agent

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"headnode/protocol"
)

// ------------------------------------------------------------ test helpers

// fakeSystemd answers for systemctl and journalctl, so these tests run on any system, with no
// systemd. It also switches the checks that look at the real machine, and records every command
// that was "run", as "name arg arg".
type fakeSystemd struct {
	mu    sync.Mutex
	calls []string
	root  bool
	// answer returns what the program prints and whether it failed.
	answer func(name string, args []string) (stdout, stderr string, err error)
}

func useFakeSystemd(t *testing.T, root bool, answer func(name string, args []string) (string, string, error)) *fakeSystemd {
	t.Helper()
	f := &fakeSystemd{root: root, answer: answer}
	oldRun, oldSupported, oldRunning, oldRoot := runCommand, servicesSupported, systemdRunning, runningAsRoot
	runCommand = func(ctx context.Context, name string, args ...string) (string, string, error) {
		f.mu.Lock()
		f.calls = append(f.calls, name+" "+strings.Join(args, " "))
		f.mu.Unlock()
		return f.answer(name, args)
	}
	servicesSupported = true
	systemdRunning = func() bool { return true }
	runningAsRoot = func() bool { return f.root }
	t.Cleanup(func() {
		runCommand, servicesSupported, systemdRunning, runningAsRoot = oldRun, oldSupported, oldRunning, oldRoot
		setWatched(nil)
	})
	return f
}

func (f *fakeSystemd) ran() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

// exitError is a real *exec.ExitError (the test program refusing an unknown flag), the way
// systemctl fails: the program ran and said no.
func exitError(t *testing.T) error {
	t.Helper()
	err := exec.Command(os.Args[0], "-test.nosuchflag").Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("could not make an exit error: %v", err)
	}
	return err
}

const unitListOutput = `  accounts-daemon.service        loaded    active   running Accounts Service
● apache2.service                not-found inactive dead    apache2.service
  caddy.service                  loaded    failed   failed  Caddy web server
  getty@tty1.service             loaded    active   running Getty on tty1
  user@1000.service              loaded    active   running User Manager for UID 1000
  ssh.service                    loaded    active   running OpenBSD Secure Shell server
  cron.socket                    loaded    active   running not a service
`

const unitFilesOutput = `accounts-daemon.service   enabled  enabled
caddy.service             enabled  enabled
getty@.service            enabled  enabled
ssh.service               disabled enabled
nginx.service             disabled enabled
`

// ------------------------------------------------------------ names

func TestCheckServiceName(t *testing.T) {
	for _, good := range []string{"caddy", "ssh", "getty@tty1", "systemd-fsck@dev-disk-by\\x2duuid-1234", "dbus-org.freedesktop.nm-dispatcher", "A_b:c"} {
		if err := checkServiceName(good); err != nil {
			t.Errorf("%q refused: %v", good, err)
		}
	}
	// A name that starts with a dash would be an option for systemctl; the others are not the
	// name of one service, or are a template.
	for _, bad := range []string{"", "-h", "--now", "caddy.service", "getty@.service", "getty@", "a b", "a;b", "a/b", "../x", "$(x)", "caddy\n", strings.Repeat("a", 201)} {
		if err := checkServiceName(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// ------------------------------------------------------------ reading what systemd says

func TestListServicesMergesUnitsAndUnitFiles(t *testing.T) {
	useFakeSystemd(t, false, func(name string, args []string) (string, string, error) {
		if name != "systemctl" || len(args) == 0 {
			t.Errorf("unexpected command %s %v", name, args)
		}
		switch args[0] {
		case "list-units":
			return unitListOutput, "", nil
		case "list-unit-files":
			return unitFilesOutput, "", nil
		}
		t.Errorf("unexpected systemctl %v", args)
		return "", "", nil
	})
	got, err := listServices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]protocol.Service{}
	var names []string
	for _, s := range got {
		byName[s.Name] = s
		names = append(names, s.Name)
	}
	// Sorted; no template (getty@.service) and no socket, but the instance that runs (getty@tty1)
	// is there.
	want := []string{"accounts-daemon", "apache2", "caddy", "getty@tty1", "nginx", "ssh", "user@1000"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("names = %v, want %v", names, want)
	}
	if c := byName["caddy"]; c.Active != "failed" || c.Sub != "failed" || c.Description != "Caddy web server" || c.Enabled != "enabled" {
		t.Errorf("caddy = %+v", c)
	}
	// The dot that marks a unit that is not found is not part of its name.
	if a := byName["apache2"]; a.Load != "not-found" {
		t.Errorf("apache2 = %+v, want load not-found", a)
	}
	// A unit file that is not loaded is listed as inactive: that is what an unused service is.
	if n := byName["nginx"]; n.Load != "not-loaded" || n.Active != "inactive" || n.Enabled != "disabled" {
		t.Errorf("nginx = %+v", n)
	}
	if s := byName["ssh"]; s.Enabled != "disabled" || s.Active != "active" {
		t.Errorf("ssh = %+v", s)
	}
}

func TestListServicesSaysWhenSystemctlFails(t *testing.T) {
	useFakeSystemd(t, false, func(string, []string) (string, string, error) {
		return "", "Failed to connect to bus: No such file or directory", exitError(t)
	})
	_, err := listServices(context.Background())
	if err == nil || !strings.Contains(err.Error(), "Failed to connect to bus") {
		t.Errorf("error = %v, want systemctl's own words", err)
	}
}

func TestServiceStatus(t *testing.T) {
	useFakeSystemd(t, false, func(name string, args []string) (string, string, error) {
		if args[0] != "show" {
			t.Errorf("unexpected systemctl %v", args)
		}
		switch args[1] {
		case "caddy.service":
			return "Description=Caddy web server\nLoadState=loaded\nActiveState=active\nSubState=running\nUnitFileState=enabled\n" +
				"ActiveEnterTimestamp=Tue 2026-12-01 10:00:00 UTC\nMainPID=812\nMemoryCurrent=52428800\nFragmentPath=/lib/systemd/system/caddy.service\n", "", nil
		case "idle.service":
			return "Description=Idle\nLoadState=loaded\nActiveState=inactive\nSubState=dead\nUnitFileState=disabled\nActiveEnterTimestamp=\nMainPID=0\nMemoryCurrent=[not set]\nFragmentPath=/etc/systemd/system/idle.service\n", "", nil
		case "bigmem.service":
			return "LoadState=loaded\nMemoryCurrent=18446744073709551615\n", "", nil
		}
		return "LoadState=not-found\nActiveState=inactive\nSubState=dead\n", "", nil // systemctl show answers 0 for a unit it does not know
	})
	ctx := context.Background()

	s, err := serviceStatus(ctx, "caddy")
	if err != nil {
		t.Fatal(err)
	}
	if s.Name != "caddy" || s.Active != "active" || s.Sub != "running" || s.Enabled != "enabled" || s.MainPID != 812 ||
		s.Memory != 52428800 || s.Since != "Tue 2026-12-01 10:00:00 UTC" || s.UnitFile != "/lib/systemd/system/caddy.service" {
		t.Errorf("caddy = %+v", s)
	}
	if s, err := serviceStatus(ctx, "idle"); err != nil || s.Memory != 0 || s.MainPID != 0 || s.Since != "" {
		t.Errorf("idle = %+v, %v: no memory, no PID, never started", s, err)
	}
	if s, err := serviceStatus(ctx, "bigmem"); err != nil || s.Memory != 0 {
		t.Errorf("a memory of 2^64-1 means unknown: %+v, %v", s, err)
	}
	if _, err := serviceStatus(ctx, "nosuch"); err == nil || !strings.Contains(err.Error(), "no service named nosuch") {
		t.Errorf("a unit that does not exist: error = %v", err)
	}
}

func TestServiceLogs(t *testing.T) {
	var stdout, stderr string
	var fail error
	f := useFakeSystemd(t, false, func(name string, args []string) (string, string, error) { return stdout, stderr, fail })

	stdout = "2026-12-01T10:00:00+0000 host caddy[812]: started\n"
	got, truncated, err := serviceLogs(context.Background(), "caddy", 50)
	if err != nil || got != stdout || truncated {
		t.Fatalf("logs = %q, %v, %v", got, truncated, err)
	}
	// Separate arguments, in this order, and the .service ending added by the agent.
	if ran := f.ran(); len(ran) != 1 || ran[0] != "journalctl -u caddy.service -n 50 --no-pager -o short-iso" {
		t.Errorf("ran %v", ran)
	}

	// Cut at the end: the newest lines are the ones that matter.
	stdout = strings.Repeat("x", servicesLogMaxBytes) + "NEWEST"
	got, truncated, err = serviceLogs(context.Background(), "caddy", 50)
	if err != nil || !truncated || len(got) > servicesLogMaxBytes+8 || !strings.HasSuffix(got, "NEWEST") {
		t.Errorf("a long log: truncated %v, len %d, err %v", truncated, len(got), err)
	}

	// An account that may not read the journal: journalctl answers with nothing and a hint.
	stdout, stderr = "-- No entries --\n", "Hint: You are currently not seeing messages from other users and the system.\n      Users in groups 'adm', 'systemd-journal' can see all messages."
	if _, _, err = serviceLogs(context.Background(), "caddy", 50); err == nil || !strings.Contains(err.Error(), "usermod -aG systemd-journal") {
		t.Errorf("no permission: error = %v, want the fix", err)
	}
	// The same when journalctl refuses outright.
	stdout, stderr, fail = "", "No journal files were opened due to insufficient permissions.", exitError(t)
	if _, _, err = serviceLogs(context.Background(), "caddy", 50); err == nil || !strings.Contains(err.Error(), "usermod -aG systemd-journal") {
		t.Errorf("refused: error = %v, want the fix", err)
	}
	// A service that printed nothing is not a permission problem.
	stdout, stderr, fail = "-- No entries --\n", "", nil
	if got, _, err := serviceLogs(context.Background(), "caddy", 50); err != nil || got == "" {
		t.Errorf("no entries: %q, %v", got, err)
	}
}

// ------------------------------------------------------------ the session

func TestServicesSessionChecksEveryRequest(t *testing.T) {
	f := useFakeSystemd(t, true, func(string, []string) (string, string, error) { return "", "", nil })
	var reported []protocol.ServiceChange
	s := &servicesSession{report: func(c protocol.ServiceChange) { reported = append(reported, c) }}

	for _, body := range []string{
		`not json`,
		`{"id":1,"op":"explode"}`,
		`{"id":2,"op":"status"}`,
		`{"id":3,"op":"status","unit":"-h"}`,
		`{"id":4,"op":"restart","unit":"caddy.service"}`,
		`{"id":5,"op":"restart","unit":"a b"}`,
		`{"id":6,"op":"logs","unit":"caddy","tail":2001}`,
		`{"id":7,"op":"logs","unit":"caddy","tail":-1}`,
		`{"id":8,"op":"stop","unit":"getty@"}`,
	} {
		resp := s.handle(context.Background(), []byte(body))
		if resp.OK || resp.Error == "" {
			t.Errorf("%s: answered %+v, want a refusal", body, resp)
		}
	}
	if ran := f.ran(); len(ran) != 0 {
		t.Errorf("a refused request still ran %v", ran)
	}
	if len(reported) != 0 {
		t.Errorf("refused requests were reported as changes: %v", reported)
	}
}

func TestServicesSessionChangesOnlyAsRoot(t *testing.T) {
	f := useFakeSystemd(t, false, func(string, []string) (string, string, error) { return "", "", nil })
	var reported []protocol.ServiceChange
	s := &servicesSession{report: func(c protocol.ServiceChange) { reported = append(reported, c) }}

	for _, op := range []string{"start", "stop", "restart"} {
		resp := s.handle(context.Background(), []byte(`{"id":1,"op":"`+op+`","unit":"caddy"}`))
		if resp.OK || !strings.Contains(resp.Error, "does not run as root") {
			t.Errorf("%s as a non-root agent: %+v", op, resp)
		}
	}
	if ran := f.ran(); len(ran) != 0 || len(reported) != 0 {
		t.Errorf("a non-root agent ran %v and reported %v", ran, reported)
	}

	// Looking is allowed to everybody.
	if resp := s.handle(context.Background(), []byte(`{"id":2,"op":"logs","unit":"caddy"}`)); !resp.OK {
		t.Errorf("logs as a non-root agent: %+v", resp)
	}
}

func TestServicesSessionRootChangesAndReports(t *testing.T) {
	var fail error
	var stderr string
	f := useFakeSystemd(t, true, func(string, []string) (string, string, error) { return "", stderr, fail })
	var reported []protocol.ServiceChange
	s := &servicesSession{report: func(c protocol.ServiceChange) { reported = append(reported, c) }}

	resp := s.handle(context.Background(), []byte(`{"id":7,"op":"restart","unit":"caddy"}`))
	if !resp.OK || resp.ID != 7 || resp.Command != "systemctl restart caddy.service" {
		t.Fatalf("restart = %+v", resp)
	}
	if ran := f.ran(); len(ran) != 1 || ran[0] != "systemctl restart caddy.service" {
		t.Errorf("ran %v", ran)
	}
	if len(reported) != 1 || reported[0].Op != "restart" || reported[0].Unit != "caddy" || !reported[0].OK || reported[0].Command != "systemctl restart caddy.service" {
		t.Errorf("reported %+v", reported)
	}

	// systemd's refusal is a change that was tried: it is passed on and it is reported.
	fail, stderr = exitError(t), "Failed to stop caddy.service: Unit caddy.service not loaded."
	resp = s.handle(context.Background(), []byte(`{"id":8,"op":"stop","unit":"caddy"}`))
	if resp.OK || !strings.Contains(resp.Error, "Unit caddy.service not loaded") {
		t.Errorf("failing stop = %+v", resp)
	}
	if len(reported) != 2 || reported[1].OK || !strings.Contains(reported[1].Error, "not loaded") {
		t.Errorf("reported %+v", reported)
	}

	// Reading is never reported.
	fail, stderr = nil, ""
	s.handle(context.Background(), []byte(`{"id":9,"op":"status","unit":"caddy"}`))
	if len(reported) != 2 {
		t.Errorf("a status was reported: %+v", reported)
	}
}

// The agent is the one thing a person must not stop from this tab: it carries the tab.
func TestServicesSessionLeavesTheAgentAlone(t *testing.T) {
	f := useFakeSystemd(t, true, func(string, []string) (string, string, error) { return "", "", nil })
	s := &servicesSession{}
	for _, op := range []string{"start", "stop", "restart"} {
		resp := s.handle(context.Background(), []byte(`{"id":1,"op":"`+op+`","unit":"`+serviceName+`"}`))
		if resp.OK || !strings.Contains(resp.Error, "the agent itself") {
			t.Errorf("%s of the agent's own service: %+v", op, resp)
		}
	}
	if ran := f.ran(); len(ran) != 0 {
		t.Errorf("ran %v", ran)
	}
}

func TestServicesSessionOnASystemWithoutSystemd(t *testing.T) {
	f := useFakeSystemd(t, true, func(string, []string) (string, string, error) { return "", "", nil })
	systemdRunning = func() bool { return false }
	resp := (&servicesSession{}).handle(context.Background(), []byte(`{"id":1,"op":"list"}`))
	if resp.OK || !strings.Contains(resp.Error, "does not run systemd") || len(f.ran()) != 0 {
		t.Errorf("answer %+v, ran %v", resp, f.ran())
	}

	servicesSupported = false
	resp = (&servicesSession{}).handle(context.Background(), []byte(`{"id":2,"op":"list"}`))
	if resp.OK || !strings.Contains(resp.Error, "only supported on Linux") {
		t.Errorf("answer %+v", resp)
	}
}

// ------------------------------------------------------------ watched units

func TestWatchedStates(t *testing.T) {
	var out string
	var fail error
	f := useFakeSystemd(t, false, func(string, []string) (string, string, error) { return out, "", fail })
	ctx := context.Background()

	// Nothing watched: nothing is run and nothing is reported.
	if got := watchedStates(ctx); got != nil || len(f.ran()) != 0 {
		t.Errorf("nothing watched: %v, ran %v", got, f.ran())
	}

	// Bad names, repeats and everything past the limit are dropped.
	names := []string{"caddy", "caddy", "-h", "a b", "ssh"}
	for i := 0; i < protocol.MaxWatched+5; i++ {
		names = append(names, "unit"+strings.Repeat("x", i)) // distinct names, more than allowed
	}
	setWatched(names)
	watched.mu.Lock()
	n, first := len(watched.units), watched.units[:2]
	watched.mu.Unlock()
	if n != protocol.MaxWatched || first[0] != "caddy" || first[1] != "ssh" {
		t.Fatalf("kept %d, starting with %v", n, first)
	}

	setWatched([]string{"caddy", "ssh", "ghost"})
	out = "failed\nactive\ninactive\n"
	got := watchedStates(ctx)
	if len(got) != 3 || got["caddy"] != "failed" || got["ssh"] != "active" || got["ghost"] != "inactive" {
		t.Errorf("states = %v", got)
	}
	if ran := f.ran(); len(ran) != 1 || ran[0] != "systemctl is-active --no-pager -- caddy.service ssh.service ghost.service" {
		t.Errorf("ran %v", ran)
	}

	// systemctl exits 3 when a unit is not active: that is the answer, not a failure.
	fail = exitError(t)
	if got := watchedStates(ctx); got["caddy"] != "failed" {
		t.Errorf("with exit status 3: %v", got)
	}

	// An answer that cannot be trusted is nothing, so the server keeps what it knew.
	out = "failed\n"
	if got := watchedStates(ctx); got != nil {
		t.Errorf("one line for three units: %v, want nil", got)
	}
	out, fail = "active\nactive\nactive\n", errors.New("fork/exec systemctl: no such file or directory")
	if got := watchedStates(ctx); got != nil {
		t.Errorf("a program that did not run: %v, want nil", got)
	}

	// Not systemd: no look at all.
	systemdRunning = func() bool { return false }
	if got := watchedStates(ctx); got != nil {
		t.Errorf("without systemd: %v", got)
	}
}
