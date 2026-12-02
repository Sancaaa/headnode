package agent

import (
	"errors"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeRunAsSystem stands in for the machine: three app accounts, a sudo, a program that
// belongs to root, and a probe that works for every account except the one it is told
// to fail. It puts everything back when the test ends.
type fakeRunAs struct {
	probed  []string
	checked []string // paths checked for root ownership
}

func fakeRunAsSystem(t *testing.T) *fakeRunAs {
	t.Helper()
	oldExe, oldLookup, oldOwn, oldLook, oldRoot, oldGroups, oldProbe :=
		executable, lookupUser, ownUID, lookPath, checkOwnedByRoot, userGroupNames, probeAccount
	t.Cleanup(func() {
		executable, lookupUser, ownUID, lookPath, checkOwnedByRoot, userGroupNames, probeAccount =
			oldExe, oldLookup, oldOwn, oldLook, oldRoot, oldGroups, oldProbe
		setRunAsState(nil, nil, "", "")
	})

	fake := &fakeRunAs{}
	executable = func() (string, error) { return "/usr/local/bin/headnode-agent", nil }
	ownUID = func() int { return 1000 } // the agent runs as hn
	lookPath = func(string) (string, error) { return "/usr/bin/sudo", nil }
	accounts := map[string]string{"app1": "2001", "app2": "2002", "toor": "0", "hn": "1000", "dev": "2003", "dock": "2004"}
	lookupUser = func(name string) (*user.User, error) {
		uid, ok := accounts[name]
		if !ok {
			return nil, user.UnknownUserError(name)
		}
		return &user.User{Username: name, Uid: uid, Gid: uid}, nil
	}
	userGroupNames = func(u *user.User) ([]string, error) {
		switch u.Username {
		case "dev":
			return []string{"dev", "sudo"}, nil
		case "dock":
			return []string{"dock", "docker"}, nil
		}
		return []string{u.Username}, nil
	}
	checkOwnedByRoot = func(path string) error {
		fake.checked = append(fake.checked, path)
		return nil
	}
	probeAccount = func(sudo, exe, name string) error {
		fake.probed = append(fake.probed, name)
		if name == "app2" {
			return errors.New("sudo: a password is required") // no sudoers rule for it
		}
		return nil
	}
	setRunAsState(nil, nil, "", "")
	return fake
}

func TestSetupRunAsKeepsOnlyTheAccountsThatPassEveryCheck(t *testing.T) {
	fake := fakeRunAsSystem(t)

	setupRunAs([]string{"app1", "app2", "toor", "hn", "dev", "dock", "ghost"})

	_, accounts, docker := runAsHello()
	// app2: the probe failed. toor: uid 0 under another name. hn: the agent's own account.
	// dev: in the sudo group. ghost: no such account. dock is kept, and reported.
	if got, want := strings.Join(accounts, ","), "app1,dock"; got != want {
		t.Errorf("accounts = %q, want %q", got, want)
	}
	if got := strings.Join(docker, ","); got != "dock" {
		t.Errorf("docker accounts = %q, want dock", got)
	}
	// The sudo probe is the last check: an account that is refused earlier is never tried.
	if got, want := strings.Join(fake.probed, ","), "app1,app2,dock"; got != want {
		t.Errorf("probed = %q, want %q", got, want)
	}
	for _, name := range []string{"app1", "dock"} {
		if !runAsAllowed(name) {
			t.Errorf("%s is not allowed", name)
		}
	}
	for _, name := range []string{"app2", "toor", "hn", "dev", "ghost", "root", "", "app1 "} {
		if runAsAllowed(name) {
			t.Errorf("%q is allowed", name)
		}
	}
}

// D-76: the agent starts by the same rule `headnode add` used: a sudo account is allowed only
// when the agent's own account may use sudo, and root and the agent itself never are.
func TestSetupRunAsAllowsASudoAccountOnlyWhenTheAgentMayUseSudoToo(t *testing.T) {
	fakeRunAsSystem(t)
	oldName, oldGroups := agentName, userGroupNames
	t.Cleanup(func() { agentName, userGroupNames = oldName, oldGroups })
	agentName = func() string { return "hn" }
	agentGroups := []string{"hn"}
	inner := userGroupNames // the fake of fakeRunAsSystem: dev is in sudo
	userGroupNames = func(u *user.User) ([]string, error) {
		if u.Username == "hn" {
			return agentGroups, nil
		}
		return inner(u)
	}

	setupRunAs([]string{"app1", "dev"}) // the agent may not use sudo
	if _, accounts, _ := runAsHello(); strings.Join(accounts, ",") != "app1" {
		t.Errorf("accounts = %v, want only app1 while the agent may not use sudo", accounts)
	}

	agentGroups = []string{"hn", "sudo"}
	setupRunAs([]string{"app1", "dev", "toor", "hn"})
	if _, accounts, _ := runAsHello(); strings.Join(accounts, ",") != "app1,dev" {
		t.Errorf("accounts = %v, want app1 and dev (toor is uid 0 and hn is the agent)", accounts)
	}
}

// D-73 R4: the program, and the folder it is in, must belong to root.
func TestSetupRunAsIsOffUnlessTheProgramAndItsFolderAreRootsAndPrivate(t *testing.T) {
	fake := fakeRunAsSystem(t)
	checkOwnedByRoot = func(path string) error {
		fake.checked = append(fake.checked, path)
		if path == filepath.Dir("/usr/local/bin/headnode-agent") {
			return errors.New("its mode 775 lets its group write to it")
		}
		return nil
	}

	setupRunAs([]string{"app1"})

	if _, accounts, _ := runAsHello(); len(accounts) != 0 {
		t.Errorf("accounts = %v, want none when the folder is writable by a group", accounts)
	}
	if len(fake.probed) != 0 {
		t.Errorf("sudo was run although run-as is off: %v", fake.probed)
	}
	if want := []string{"/usr/local/bin/headnode-agent", filepath.Dir("/usr/local/bin/headnode-agent")}; !slices.Equal(fake.checked, want) {
		t.Errorf("checked %v, want the program and its folder: %v", fake.checked, want)
	}
}

func TestSetupRunAsIsOffWithoutSudoOrWithNothingAsked(t *testing.T) {
	fake := fakeRunAsSystem(t)
	lookPath = func(string) (string, error) { return "", errors.New("not found") }
	setupRunAs([]string{"app1"})
	if _, accounts, _ := runAsHello(); len(accounts) != 0 {
		t.Errorf("accounts = %v without sudo", accounts)
	}

	lookPath = func(string) (string, error) { return "/usr/bin/sudo", nil }
	setupRunAs(nil)
	if len(fake.checked) != 2 { // only the first call looked at the program
		t.Errorf("an empty list still checked the program: %v", fake.checked)
	}
	if _, accounts, _ := runAsHello(); len(accounts) != 0 {
		t.Errorf("accounts = %v for an empty list", accounts)
	}
}

// Whatever asks for it, the agent starts the helper only for an account on its own list,
// through sudo, with every argument separate (CLAUDE.md: never a shell).
func TestHelperCmdIsSudoWithSeparateArgumentsAndOnlyForAllowedAccounts(t *testing.T) {
	fakeRunAsSystem(t)
	setupRunAs([]string{"app1"})

	cmd, err := helperCmd("app1", "shell")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/usr/bin/sudo", "-n", "-u", "app1", "--", "/usr/local/bin/headnode-agent", "helper", "shell"}
	if !slices.Equal(cmd.Args, want) {
		t.Errorf("command = %q, want %q", cmd.Args, want)
	}
	for _, a := range cmd.Args {
		if a == "sh" || a == "-c" || strings.HasSuffix(a, "/sh") || strings.HasSuffix(a, "/bash") {
			t.Errorf("the command goes through a shell: %q", cmd.Args)
		}
	}
	for _, env := range cmd.Env {
		if strings.HasPrefix(env, "HEADNODE") || strings.Contains(strings.ToLower(env), "secret") {
			t.Errorf("the environment of the helper carries %q", env)
		}
	}

	// Not on the list: root, an account the probe refused, a name made to look like an option.
	for _, name := range []string{"root", "app2", "-u", "app1 ", "", "app1;id", "app1\nroot"} {
		if cmd, err := helperCmd(name, "shell"); err == nil {
			t.Errorf("helperCmd(%q) = %q, want a refusal", name, cmd.Args)
		}
	}
}
