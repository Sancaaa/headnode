package agent

import (
	"bytes"
	"errors"
	"os"
	"os/user"
	"strings"
	"testing"
)

// Tests for `sudo headnode add|remove` and `headnode user` (M13, D-74). They stand on
// fakeSystem (service_test.go), so they run where the service tests run: on Linux.

const testExe = "/usr/local/bin/headnode-agent"

// fakeAccounts is fakeSystem plus a machine with some accounts, an agent installed as
// alice, a visudo that accepts what it is given, and a program that belongs to root. The
// systemctl calls made after the install are recorded.
func fakeAccounts(t *testing.T) (calls *[]string, sudoersTexts *[]string) {
	t.Helper()
	calls = fakeSystem(t, true)

	uids := map[string]string{"alice": "1000", "app1": "2001", "app2": "2002", "toor": "0", "dev": "2003", "dock": "2004"}
	lookupUser = func(name string) (*user.User, error) {
		uid, ok := uids[name]
		if !ok {
			return nil, user.UnknownUserError(name)
		}
		return &user.User{Username: name, Uid: uid, Gid: uid}, nil
	}
	oldGroups, oldCheck, oldOwned, oldLook := userGroupNames, checkSudoers, checkOwnedByRoot, lookPath
	t.Cleanup(func() { userGroupNames, checkSudoers, checkOwnedByRoot, lookPath = oldGroups, oldCheck, oldOwned, oldLook })
	userGroupNames = func(u *user.User) ([]string, error) {
		switch u.Username {
		case "dev":
			return []string{"dev", "sudo"}, nil
		case "dock":
			return []string{"dock", "docker"}, nil
		}
		return []string{u.Username}, nil
	}
	var texts []string
	sudoersTexts = &texts
	checkSudoers = func(file string) error {
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		texts = append(texts, string(data))
		return nil
	}
	checkOwnedByRoot = func(string) error { return nil }
	lookPath = func(string) (string, error) { return "/usr/bin/sudo", nil }

	if err := installSystemdService(enrolledConfig(t), "alice", nil); err != nil {
		t.Fatal(err)
	}
	*calls = nil
	return calls, sudoersTexts
}

func unitText(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(unitPath())
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func sudoersText(t *testing.T) (string, bool) {
	t.Helper()
	data, err := os.ReadFile(sudoersFile)
	if errors.Is(err, os.ErrNotExist) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(data), true
}

func rule(accounts string) string {
	return "Defaults!" + testExe + " !requiretty\nalice ALL=(" + accounts + ") NOPASSWD: " + testExe + " helper *\n"
}

func TestAddPutsTheRuleOnTheUnitAndRestartsTheAgent(t *testing.T) {
	calls, checked := fakeAccounts(t)
	var out bytes.Buffer

	if err := AddRunAs([]string{"app1"}, &out); err != nil {
		t.Fatal(err)
	}
	// The rule is exactly the two lines of D-73: the agent's account may run THIS program,
	// in helper mode, as app1, and nothing else.
	if got, ok := sudoersText(t); !ok || got != rule("app1") {
		t.Errorf("sudoers = %q, want %q", got, rule("app1"))
	}
	info, _ := os.Stat(sudoersFile)
	if info.Mode().Perm() != 0o440 {
		t.Errorf("the sudoers file has mode %o, want 0440", info.Mode().Perm())
	}
	// visudo saw it before it was put in place.
	if len(*checked) != 1 || (*checked)[0] != rule("app1") {
		t.Errorf("visudo checked %q", *checked)
	}
	if !strings.Contains(unitText(t), " run -config ") || !strings.Contains(unitText(t), " -run-as app1\n") {
		t.Errorf("the unit does not carry the account:\n%s", unitText(t))
	}
	if !strings.Contains(unitText(t), "User=alice\n") {
		t.Errorf("the unit lost its user:\n%s", unitText(t))
	}
	if got := strings.Join(*calls, "|"); got != "daemon-reload|restart headnode-agent" {
		t.Errorf("systemctl calls = %q", got)
	}
	if !strings.Contains(out.String(), "alice can act as: app1") || !strings.Contains(out.String(), "restarted") {
		t.Errorf("output = %q", out.String())
	}

	// A second account is added to the first, in one rule.
	*calls = nil
	if err := AddRunAs([]string{"app2"}, &out); err != nil {
		t.Fatal(err)
	}
	if got, _ := sudoersText(t); got != rule("app1,app2") {
		t.Errorf("sudoers = %q, want %q", got, rule("app1,app2"))
	}
	if !strings.Contains(unitText(t), " -run-as app1,app2\n") {
		t.Errorf("the unit does not carry both:\n%s", unitText(t))
	}

	// An account that is already there changes nothing and restarts nothing.
	*calls = nil
	out.Reset()
	if err := AddRunAs([]string{"app1"}, &out); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 0 || !strings.Contains(out.String(), "already in the list") {
		t.Errorf("adding again: calls %v, output %q", *calls, out.String())
	}
}

// D-73: root, the agent's own account and the groups that are root by another road are
// never accounts to act as, and one bad name changes nothing at all.
func TestAddRefusesWhatIsNotSafeAndChangesNothing(t *testing.T) {
	calls, _ := fakeAccounts(t)
	before := unitText(t)

	for _, bad := range []string{
		"root",     // by name
		"toor",     // uid 0 under another name
		"alice",    // the account the agent runs as
		"dev",      // in the sudo group
		"ghost",    // not an account
		"Bad Name", // not a name
		"-u",       // not an account name, and an option to sudo
	} {
		err := AddRunAs([]string{"app1", bad}, &bytes.Buffer{}) // app1 is fine: it must not be added either
		if err == nil {
			t.Errorf("adding %q was accepted", bad)
		}
	}
	if unitText(t) != before {
		t.Error("the unit was changed by a refused add")
	}
	if _, ok := sudoersText(t); ok {
		t.Error("a sudoers rule was written by a refused add")
	}
	if len(*calls) != 0 {
		t.Errorf("systemctl was called by a refused add: %v", *calls)
	}
}

// D-76: an account that may use sudo is refused, unless the agent's own account may use sudo
// too, when allowing it gives nothing away. Root and the agent itself stay refused.
func TestAddAllowsASudoAccountWhenTheAgentMayUseSudoToo(t *testing.T) {
	fakeAccounts(t)
	inner := userGroupNames
	userGroupNames = func(u *user.User) ([]string, error) {
		if u.Username == "alice" { // the agent's account
			return []string{"alice", "sudo"}, nil
		}
		return inner(u)
	}

	var out bytes.Buffer
	if err := AddRunAs([]string{"dev"}, &out); err != nil { // dev is in the sudo group
		t.Fatalf("add a sudo account as a sudo agent: %v", err)
	}
	if !strings.Contains(out.String(), "WARNING") || !strings.Contains(out.String(), "may use sudo") ||
		!strings.Contains(out.String(), "own password") {
		t.Errorf("no warning that says the password is still asked: %q", out.String())
	}
	if !strings.Contains(unitText(t), " -run-as dev\n") {
		t.Errorf("the account was not added:\n%s", unitText(t))
	}

	for _, bad := range []string{"toor", "alice"} {
		if err := AddRunAs([]string{bad}, &bytes.Buffer{}); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}

func TestAddWarnsAboutTheDockerGroupButAddsTheAccount(t *testing.T) {
	fakeAccounts(t)
	var out bytes.Buffer
	if err := AddRunAs([]string{"dock"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "WARNING") || !strings.Contains(out.String(), "docker") {
		t.Errorf("no warning in %q", out.String())
	}
	if !strings.Contains(unitText(t), " -run-as dock\n") {
		t.Error("the account was not added")
	}
}

// Only root, and only where the agent is installed.
func TestAddNeedsRootAndAnInstalledAgent(t *testing.T) {
	calls, _ := fakeAccounts(t)
	isRoot = func() bool { return false }
	if err := AddRunAs([]string{"app1"}, &bytes.Buffer{}); !errors.Is(err, errNotRootAccounts) {
		t.Errorf("as a normal user: error = %v, want %v", err, errNotRootAccounts)
	}
	if err := RemoveRunAs([]string{"app1"}, &bytes.Buffer{}); !errors.Is(err, errNotRootAccounts) {
		t.Errorf("remove as a normal user: error = %v", err)
	}
	if len(*calls) != 0 {
		t.Errorf("systemctl was called without root: %v", *calls)
	}

	fakeSystem(t, true) // a machine with no service installed
	if err := AddRunAs([]string{"app1"}, &bytes.Buffer{}); !errors.Is(err, errNoService) {
		t.Errorf("with no service: error = %v, want %v", err, errNoService)
	}
	if err := AddRunAs(nil, &bytes.Buffer{}); err == nil {
		t.Error("add with no name was accepted")
	}
}

// An agent that runs as root has no other account to switch from.
func TestAddIsRefusedWhenTheAgentRunsAsRoot(t *testing.T) {
	fakeSystem(t, true)
	lookupUser = func(name string) (*user.User, error) { return &user.User{Username: name, Uid: "2001", Gid: "2001"}, nil }
	if err := installSystemdService(enrolledConfig(t), "root", nil); err != nil {
		t.Fatal(err)
	}
	err := AddRunAs([]string{"app1"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "runs as root") {
		t.Errorf("error = %v, want it to say the agent runs as root", err)
	}
}

// A rule visudo does not accept is never put in place, and the unit is not touched: the
// host is exactly as it was.
func TestAddStopsWhenVisudoRefusesTheRule(t *testing.T) {
	calls, _ := fakeAccounts(t)
	checkSudoers = func(string) error { return errors.New("visudo: syntax error") }
	before := unitText(t)

	err := AddRunAs([]string{"app1"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "nothing was changed") {
		t.Fatalf("error = %v", err)
	}
	if unitText(t) != before || len(*calls) != 0 {
		t.Error("the unit was changed or the agent restarted although the rule was refused")
	}
	if _, ok := sudoersText(t); ok {
		t.Error("a sudoers rule is in place")
	}
	// No half written file is left next to it either.
	if entries, _ := os.ReadDir(strings.TrimSuffix(sudoersFile, "headnode-agent")); len(entries) != 0 {
		t.Errorf("leftovers in the sudoers folder: %v", entries)
	}
}

func TestRemoveTakesTheAccountAwayAndTheRuleWithTheLastOne(t *testing.T) {
	calls, _ := fakeAccounts(t)
	if err := AddRunAs([]string{"app1", "app2"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	*calls = nil

	var out bytes.Buffer
	if err := RemoveRunAs([]string{"app1"}, &out); err != nil {
		t.Fatal(err)
	}
	if got, _ := sudoersText(t); got != rule("app2") {
		t.Errorf("sudoers = %q, want %q", got, rule("app2"))
	}
	if !strings.Contains(unitText(t), " -run-as app2\n") {
		t.Errorf("the unit:\n%s", unitText(t))
	}
	if got := strings.Join(*calls, "|"); got != "daemon-reload|restart headnode-agent" {
		t.Errorf("systemctl calls = %q", got)
	}

	if err := RemoveRunAs([]string{"app2"}, &out); err != nil {
		t.Fatal(err)
	}
	if _, ok := sudoersText(t); ok {
		t.Error("the sudoers rule is still there with no account left")
	}
	if strings.Contains(unitText(t), "-run-as") {
		t.Errorf("the unit still has accounts:\n%s", unitText(t))
	}
	if !strings.Contains(out.String(), "Run as is off") {
		t.Errorf("output = %q", out.String())
	}

	// Something that was never added is an error, and changes nothing.
	*calls = nil
	err := RemoveRunAs([]string{"ghost"}, &out)
	if err == nil || !strings.Contains(err.Error(), "not in the list") || len(*calls) != 0 {
		t.Errorf("removing what is not there: error %v, calls %v", err, *calls)
	}
}

func TestAccountsListsTheUnitsAccounts(t *testing.T) {
	fakeAccounts(t)
	var out bytes.Buffer
	if err := ListRunAs(&out); err != nil || !strings.Contains(out.String(), "no other account") {
		t.Errorf("with none: %q, %v", out.String(), err)
	}
	if err := AddRunAs([]string{"app1", "app2"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := ListRunAs(&out); err != nil || !strings.Contains(out.String(), "alice can act as: app1, app2") {
		t.Errorf("with two: %q, %v", out.String(), err)
	}
	fakeSystem(t, true)
	if err := ListRunAs(&out); !errors.Is(err, errNoService) {
		t.Errorf("with no service: %v", err)
	}
}

// D-74: installing again (an update, or a new --user) must not forget the accounts, and a
// new account for the agent must be given the rule, because the rule names the old one.
func TestInstallAgainKeepsTheAccountsAndMovesTheRuleWithTheUser(t *testing.T) {
	fakeAccounts(t)
	if err := AddRunAs([]string{"app1", "app2"}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}

	if err := installSystemdService(enrolledConfig(t), "alice", nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(unitText(t), " -run-as app1,app2\n") {
		t.Errorf("an install again forgot the accounts:\n%s", unitText(t))
	}

	// The agent now runs as dev: the rule must say dev, or sudo would refuse the agent.
	if err := installSystemdService(enrolledConfig(t), "dev", nil); err != nil {
		t.Fatal(err)
	}
	got, _ := sudoersText(t)
	if want := "dev ALL=(app1,app2) NOPASSWD: " + testExe + " helper *"; !strings.Contains(got, want) || strings.Contains(got, "alice") {
		t.Errorf("sudoers = %q, want a rule for dev", got)
	}
	if !strings.Contains(unitText(t), "User=dev\n") || !strings.Contains(unitText(t), " -run-as app1,app2\n") {
		t.Errorf("the unit:\n%s", unitText(t))
	}
}

func TestParseUnitReadsWhatUnitFileWrites(t *testing.T) {
	for _, c := range []struct {
		user   string
		runAs  []string
		config string
	}{
		{"alice", []string{"app1", "app2"}, "/etc/headnode/agent.json"},
		{"alice", nil, "/etc/headnode/agent.json"},
		{"", nil, "/etc/headnode/agent.json"},
		{"root", []string{"app1"}, "/etc/headnode/agent.json"},
	} {
		text, err := unitFile(testExe, c.config, c.user, c.runAs)
		if err != nil {
			t.Fatal(err)
		}
		got, err := parseUnit(text)
		if err != nil {
			t.Fatalf("%+v: %v", c, err)
		}
		if got.exe != testExe || got.config != c.config || got.user != c.user || strings.Join(got.runAs, ",") != strings.Join(c.runAs, ",") {
			t.Errorf("%+v read back as %+v", c, got)
		}
	}
	if _, err := parseUnit("[Service]\nRestart=always\n"); err == nil {
		t.Error("a unit this program did not write was accepted")
	}
	if _, err := parseUnit("[Service]\nExecStart=" + testExe + " run -config /etc/headnode/agent.json -run-as root\n"); err == nil {
		t.Error("a unit that lists root was accepted")
	}
}
