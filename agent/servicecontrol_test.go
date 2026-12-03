package agent

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"headnode/protocol"
)

// Tests for `sudo headnode allow-service|deny-service|allowed-services` and for the agent's side
// (M17, D-93). They stand on fakeAccounts (accounts_test.go): an agent installed as alice, a visudo
// that accepts what it is given, and a systemctl that only records.

const testCtl = "/usr/bin/systemctl"

// fakeServiceControl is fakeAccounts plus a machine that has sudo and systemctl, and services
// "caddy", "ssh" and "getty@tty1" (but not "nope").
func fakeServiceControl(t *testing.T) (calls *[]string, checked *[]string) {
	t.Helper()
	calls, checked = fakeAccounts(t)

	oldLook, oldReal, oldState := lookPath, realPath, unitLoadState
	t.Cleanup(func() { lookPath, realPath, unitLoadState = oldLook, oldReal, oldState })
	lookPath = func(name string) (string, error) {
		switch name {
		case "sudo":
			return "/usr/bin/sudo", nil
		case "systemctl":
			return testCtl, nil
		}
		return "", exec.ErrNotFound
	}
	realPath = func(p string) (string, error) { return p, nil }
	unitLoadState = func(name string) (string, error) {
		if name == "nope" {
			return "not-found", nil
		}
		return "loaded", nil
	}
	return calls, checked
}

func servicesSudoersText(t *testing.T) (string, bool) {
	t.Helper()
	data, err := os.ReadFile(servicesSudoersFile)
	if errors.Is(err, os.ErrNotExist) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(data), true
}

// servicesRuleText is what the file must say for these services: the three commands of each, with the
// arguments spelled out, and nothing else.
func servicesRuleText(user string, units ...string) string {
	text := "Defaults:" + user + " !requiretty\n"
	for _, u := range units {
		text += user + " ALL=(root) NOPASSWD: " +
			testCtl + " start " + u + ".service, " +
			testCtl + " stop " + u + ".service, " +
			testCtl + " restart " + u + ".service\n"
	}
	return text
}

func TestParseServiceControl(t *testing.T) {
	for list, want := range map[string]string{
		"":                       "",
		"none":                   "",
		"caddy":                  "caddy",
		"caddy, ssh,caddy":       "caddy,ssh",
		"getty@tty1,actions.a-b": "getty@tty1,actions.a-b",
	} {
		got, err := ParseServiceControl(list)
		if err != nil || strings.Join(got, ",") != want {
			t.Errorf("ParseServiceControl(%q) = %v, %v; want %q", list, got, err, want)
		}
	}
	// What would mean something to sudo or systemd, what is not one service, and the agent itself.
	for _, bad := range []string{"a;b", "a b", "caddy.service", "-h", "a:b", `a\x2db`, "a*", "a[1]", "a=b", "getty@", serviceName} {
		if _, err := ParseServiceControl(bad); err == nil {
			t.Errorf("ParseServiceControl(%q) was accepted", bad)
		}
	}
}

func TestAllowServicesWritesAnExactRuleAndRestartsTheAgent(t *testing.T) {
	calls, checked := fakeServiceControl(t)
	var out bytes.Buffer

	if err := AllowServices([]string{"caddy"}, &out); err != nil {
		t.Fatal(err)
	}
	// The rule is only the three commands, for this service, as root: no wildcard, no `enable`.
	if got, ok := servicesSudoersText(t); !ok || got != servicesRuleText("alice", "caddy") {
		t.Errorf("sudoers = %q, want %q", got, servicesRuleText("alice", "caddy"))
	}
	info, _ := os.Stat(servicesSudoersFile)
	if info.Mode().Perm() != 0o440 {
		t.Errorf("the sudoers file has mode %o, want 0440", info.Mode().Perm())
	}
	// visudo saw it before it was put in place.
	if len(*checked) != 1 || (*checked)[0] != servicesRuleText("alice", "caddy") {
		t.Errorf("visudo checked %q", *checked)
	}
	// The run-as rule is another file, and was not touched.
	if _, ok := sudoersText(t); ok {
		t.Error("the run-as sudoers file was written")
	}
	if !strings.Contains(unitText(t), " -service-control caddy\n") || !strings.Contains(unitText(t), "User=alice\n") {
		t.Errorf("the unit:\n%s", unitText(t))
	}
	if got := strings.Join(*calls, "|"); got != "daemon-reload|restart headnode-agent" {
		t.Errorf("systemctl calls = %q", got)
	}
	if !strings.Contains(out.String(), "alice can start, stop and restart as root: caddy") || !strings.Contains(out.String(), "restarted") {
		t.Errorf("output = %q", out.String())
	}

	// A second service goes in the same rule, sorted.
	*calls = nil
	if err := AllowServices([]string{"ssh", "getty@tty1"}, &out); err != nil {
		t.Fatal(err)
	}
	if got, _ := servicesSudoersText(t); got != servicesRuleText("alice", "caddy", "getty@tty1", "ssh") {
		t.Errorf("sudoers = %q", got)
	}
	if !strings.Contains(unitText(t), " -service-control caddy,getty@tty1,ssh\n") {
		t.Errorf("the unit:\n%s", unitText(t))
	}

	// One that is there already changes nothing and restarts nothing.
	*calls = nil
	out.Reset()
	if err := AllowServices([]string{"caddy"}, &out); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 0 || !strings.Contains(out.String(), "already in the list") {
		t.Errorf("allowing again: calls %v, output %q", *calls, out.String())
	}
}

// D-93: what is not one safe service name, the agent itself and a typo are refused, and one bad name
// changes nothing at all: no rule, no unit change, no restart.
func TestAllowServicesRefusesWhatIsNotSafeAndChangesNothing(t *testing.T) {
	calls, _ := fakeServiceControl(t)
	before := unitText(t)

	for _, names := range [][]string{
		{"a;b"}, {"caddy.service"}, {"a:b"}, {"*"}, {serviceName}, {"nope"},
		{"caddy", "nope"}, // the good one must not be written because of the bad one
	} {
		if err := AllowServices(names, &bytes.Buffer{}); err == nil {
			t.Errorf("AllowServices(%v) was accepted", names)
		}
	}
	if _, ok := servicesSudoersText(t); ok {
		t.Error("a rule was written for a refused name")
	}
	if unitText(t) != before || len(*calls) != 0 {
		t.Errorf("the unit changed or systemctl was called: %v\n%s", *calls, unitText(t))
	}
	if err := AllowServices(nil, &bytes.Buffer{}); err == nil {
		t.Error("allowing nothing was accepted")
	}
}

func TestAllowServicesNeedsRootAnInstalledAgentAndANonRootAgent(t *testing.T) {
	fakeServiceControl(t)

	isRoot = func() bool { return false }
	if err := AllowServices([]string{"caddy"}, &bytes.Buffer{}); !errors.Is(err, errNotRootServices) {
		t.Errorf("as a normal user: %v", err)
	}
	isRoot = func() bool { return true }

	// An agent that runs as root changes every service already.
	if err := installSystemdService(enrolledConfig(t), "root", nil); err != nil {
		t.Fatal(err)
	}
	if err := AllowServices([]string{"caddy"}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "runs as root") {
		t.Errorf("for an agent that is root: %v", err)
	}

	// No unit at all.
	if err := os.Remove(unitPath()); err != nil {
		t.Fatal(err)
	}
	if err := AllowServices([]string{"caddy"}, &bytes.Buffer{}); !errors.Is(err, errNoService) {
		t.Errorf("with no service installed: %v", err)
	}
}

func TestAllowServicesStopsWhenVisudoRefusesTheRule(t *testing.T) {
	calls, _ := fakeServiceControl(t)
	checkSudoers = func(string) error { return errors.New("visudo: syntax error") }
	before := unitText(t)

	err := AllowServices([]string{"caddy"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "did not pass visudo") {
		t.Fatalf("err = %v", err)
	}
	if unitText(t) != before || len(*calls) != 0 {
		t.Errorf("the unit changed or the agent was restarted: %v", *calls)
	}
	if _, ok := servicesSudoersText(t); ok {
		t.Error("the refused rule is in place")
	}
	// Nothing left behind next to it either.
	entries, _ := os.ReadDir(strings.TrimSuffix(servicesSudoersFile, "headnode-agent-services"))
	if len(entries) != 0 {
		t.Errorf("left behind: %v", entries)
	}
}

func TestDenyServicesTakesOneAwayAndTheRuleWithTheLastOne(t *testing.T) {
	calls, _ := fakeServiceControl(t)
	if err := AllowServices([]string{"caddy", "ssh"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	*calls = nil

	if err := DenyServices([]string{"caddy"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := servicesSudoersText(t); got != servicesRuleText("alice", "ssh") {
		t.Errorf("sudoers = %q", got)
	}
	if !strings.Contains(unitText(t), " -service-control ssh\n") || strings.Contains(unitText(t), "caddy") {
		t.Errorf("the unit:\n%s", unitText(t))
	}
	if got := strings.Join(*calls, "|"); got != "daemon-reload|restart headnode-agent" {
		t.Errorf("systemctl calls = %q", got)
	}

	var out bytes.Buffer
	if err := DenyServices([]string{"ssh"}, &out); err != nil {
		t.Fatal(err)
	}
	if _, ok := servicesSudoersText(t); ok {
		t.Error("the rule of the last service is still there")
	}
	if strings.Contains(unitText(t), "-service-control") || !strings.Contains(out.String(), "No service is left") {
		t.Errorf("unit:\n%s\noutput: %q", unitText(t), out.String())
	}

	if err := DenyServices([]string{"ssh"}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "not in the list") {
		t.Errorf("denying what is not there: %v", err)
	}
}

func TestAllowedServicesListsTheUnitsServices(t *testing.T) {
	fakeServiceControl(t)
	var out bytes.Buffer
	if err := ListServiceControl(&out); err != nil || !strings.Contains(out.String(), "only look at services") {
		t.Errorf("empty: %v, %q", err, out.String())
	}
	if err := AllowServices([]string{"caddy", "ssh"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := ListServiceControl(&out); err != nil || !strings.Contains(out.String(), "alice can start, stop and restart as root: caddy, ssh") {
		t.Errorf("listed: %v, %q", err, out.String())
	}
}

// D-93: the services must survive what already rewrites the unit: an update (install again), a new
// agent account (the rule names the account), an agent that becomes root, a run-as `add`, and the
// uninstall that removes the rule.
func TestTheServicesSurviveInstallsAndRunAsChanges(t *testing.T) {
	fakeServiceControl(t)
	if err := AllowServices([]string{"caddy"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}

	if err := installSystemdService(enrolledConfig(t), "alice", nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(unitText(t), " -service-control caddy\n") {
		t.Errorf("an install again forgot the services:\n%s", unitText(t))
	}

	// A run-as account is added: the services stay.
	if err := AddRunAs([]string{"app1"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(unitText(t), " -run-as app1 -service-control caddy\n") {
		t.Errorf("add lost the services or the account:\n%s", unitText(t))
	}
	if err := RemoveRunAs([]string{"app1"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(unitText(t), " -service-control caddy\n") {
		t.Errorf("remove lost the services:\n%s", unitText(t))
	}

	// The agent now runs as dev: the rule must say dev, or sudo would refuse the agent.
	if err := installSystemdService(enrolledConfig(t), "dev", nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := servicesSudoersText(t); got != servicesRuleText("dev", "caddy") {
		t.Errorf("sudoers = %q, want a rule for dev", got)
	}

	// Now root: it needs no list, so the flag and the rule go.
	if err := installSystemdService(enrolledConfig(t), "root", nil); err != nil {
		t.Fatal(err)
	}
	if _, ok := servicesSudoersText(t); ok || strings.Contains(unitText(t), "-service-control") {
		t.Errorf("an agent that is root kept the list:\n%s", unitText(t))
	}

	// And the uninstall takes the rule away.
	if err := installSystemdService(enrolledConfig(t), "alice", nil); err != nil {
		t.Fatal(err)
	}
	if err := AllowServices([]string{"ssh"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := uninstallSystemdService(); err != nil {
		t.Fatal(err)
	}
	if _, ok := servicesSudoersText(t); ok {
		t.Error("the services rule survived the uninstall")
	}
}

func TestParseUnitReadsTheServiceControlFlag(t *testing.T) {
	text, err := unitFileFor(unitSettings{
		exe: testExe, config: "/etc/headnode/agent.json", user: "alice",
		runAs: []string{"app1"}, services: []string{"caddy", "getty@tty1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := parseUnit(text)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got.runAs, ",") != "app1" || strings.Join(got.services, ",") != "caddy,getty@tty1" || got.user != "alice" {
		t.Errorf("read back as %+v", got)
	}

	// A name that could add a line to the unit or a command to sudoers never gets into it.
	if _, err := unitFileFor(unitSettings{exe: testExe, config: "/etc/headnode/agent.json", services: []string{"a\nExecStart=/bin/sh"}}); err == nil {
		t.Error("a service name with a line break went into the unit")
	}
}

// ------------------------------------------------------------ the agent's own side

func resetServiceControl(t *testing.T) {
	t.Helper()
	oldProbe, oldOwned, oldLook, oldReal := probeServiceControl, checkOwnedByRoot, lookPath, realPath
	t.Cleanup(func() {
		probeServiceControl, checkOwnedByRoot, lookPath, realPath = oldProbe, oldOwned, oldLook, oldReal
		setServiceControlState(nil, "", "")
	})
	checkOwnedByRoot = func(string) error { return nil }
	lookPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	realPath = func(p string) (string, error) { return p, nil }
}

func TestSetupServiceControlKeepsTheServicesThatPassTheProbe(t *testing.T) {
	useFakeSystemd(t, false, func(string, []string) (string, string, error) { return "", "", nil })
	resetServiceControl(t)
	var probed []string
	probeServiceControl = func(sudo, ctl, name string) error {
		probed = append(probed, sudo+" "+ctl+" "+name)
		if name == "ssh" {
			return errors.New("sudo: a password is required")
		}
		return nil
	}

	setupServiceControl([]string{"caddy", "ssh"})
	if got := strings.Join(serviceControlHello(), ","); got != "caddy" {
		t.Errorf("hello says %q, want only caddy", got)
	}
	if !serviceControlAllowed("caddy") || serviceControlAllowed("ssh") || serviceControlAllowed("nginx") {
		t.Error("serviceControlAllowed does not agree with the probe")
	}
	if len(probed) != 2 || probed[0] != "/usr/bin/sudo /usr/bin/systemctl caddy" {
		t.Errorf("probed %v", probed)
	}

	// An agent that is root needs no list, and offers none.
	runningAsRoot = func() bool { return true }
	setupServiceControl([]string{"caddy"})
	if len(serviceControlHello()) != 0 {
		t.Errorf("a root agent offers %v", serviceControlHello())
	}
}

func TestSetupServiceControlIsOffWhenSystemctlMayBeReplaced(t *testing.T) {
	useFakeSystemd(t, false, func(string, []string) (string, string, error) { return "", "", nil })
	resetServiceControl(t)
	probeServiceControl = func(string, string, string) error { return nil }
	checkOwnedByRoot = func(string) error { return errors.New("writable by others") }

	setupServiceControl([]string{"caddy"})
	if len(serviceControlHello()) != 0 {
		t.Errorf("offered %v although systemctl is not safe", serviceControlHello())
	}
}

// The session: an allowed service is changed through exactly the sudo command the rule names, and
// reported; anything else is refused with the command that fixes it, and nothing runs.
func TestServicesSessionChangesAnAllowedServiceThroughSudo(t *testing.T) {
	f := useFakeSystemd(t, false, func(string, []string) (string, string, error) { return "", "", nil })
	resetServiceControl(t)
	setServiceControlState([]string{"caddy"}, "/usr/bin/sudo", testCtl)
	var reported []protocol.ServiceChange
	s := &servicesSession{report: func(c protocol.ServiceChange) { reported = append(reported, c) }}

	resp := s.handle(context.Background(), []byte(`{"id":1,"op":"restart","unit":"caddy"}`))
	if !resp.OK || resp.Command != "sudo systemctl restart caddy.service" {
		t.Fatalf("restart = %+v", resp)
	}
	if ran := f.ran(); len(ran) != 1 || ran[0] != "/usr/bin/sudo -n -- /usr/bin/systemctl restart caddy.service" {
		t.Errorf("ran %v", ran)
	}
	if len(reported) != 1 || reported[0].Op != "restart" || reported[0].Unit != "caddy" || !reported[0].OK {
		t.Errorf("reported %+v", reported)
	}

	for _, op := range []string{"start", "stop", "restart"} {
		resp = s.handle(context.Background(), []byte(`{"id":2,"op":"`+op+`","unit":"ssh"}`))
		if resp.OK || !strings.Contains(resp.Error, "sudo headnode allow-service ssh") || !strings.Contains(resp.Error, "(caddy)") {
			t.Errorf("%s of a service that is not allowed: %+v", op, resp)
		}
	}
	if len(f.ran()) != 1 || len(reported) != 1 {
		t.Errorf("a refused change ran or was reported: %v %v", f.ran(), reported)
	}

	// sudo's own refusal is passed on, and it is a change that was tried, so it is reported.
	f2 := useFakeSystemd(t, false, func(string, []string) (string, string, error) {
		return "", "sudo: a password is required", exitError(t)
	})
	setServiceControlState([]string{"caddy"}, "/usr/bin/sudo", testCtl)
	reported = nil
	resp = s.handle(context.Background(), []byte(`{"id":3,"op":"stop","unit":"caddy"}`))
	if resp.OK || !strings.Contains(resp.Error, "a password is required") || len(f2.ran()) != 1 {
		t.Errorf("sudo refused: %+v, ran %v", resp, f2.ran())
	}
	if len(reported) != 1 || reported[0].OK {
		t.Errorf("reported %+v", reported)
	}
}

// Even when the list holds the agent's own unit (a hand-edited unit, a bug), nothing is run for it.
func TestServicesSessionNeverChangesTheAgentItself(t *testing.T) {
	f := useFakeSystemd(t, false, func(string, []string) (string, string, error) { return "", "", nil })
	resetServiceControl(t)
	setServiceControlState([]string{serviceName}, "/usr/bin/sudo", testCtl)
	resp := (&servicesSession{}).handle(context.Background(), []byte(`{"id":1,"op":"stop","unit":"`+serviceName+`"}`))
	if resp.OK || !strings.Contains(resp.Error, "the agent itself") || len(f.ran()) != 0 {
		t.Errorf("stop of the agent: %+v, ran %v", resp, f.ran())
	}
}
