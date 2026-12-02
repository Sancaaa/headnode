package agent

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Run as an app account (M13, D-73). The agent keeps running as one non-root account
// and, for ONE session at a time, starts a copy of itself as another account through
//
//	sudo -n -u NAME -- <this program> helper <what>
//
// The accounts are the ones root named with `-run-as` in the service unit. Three checks
// have to agree before anything runs as one: the server (an administrator, and the
// host's hello lists the name), this file (the name is in the unit's list and passed the
// checks below), and sudo (the sudoers rule install.sh wrote). This file is the agent's
// part. It is built on every system so that it is tested on the Windows laptop too;
// only what needs Linux (file ownership, the account of the agent) is in runas_linux.go.

// ParseRunAs reads the value of the -run-as flag: a comma separated list of account
// names. "" and "none" mean no accounts.
func ParseRunAs(list string) ([]string, error) {
	list = strings.TrimSpace(list)
	if list == "" || list == "none" {
		return nil, nil
	}
	var names []string
	seen := map[string]bool{}
	for _, name := range strings.Split(list, ",") {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	if err := checkRunAsNames(names); err != nil {
		return nil, err
	}
	return names, nil
}

// checkRunAsNames refuses anything that is not a plain account name, and root by name.
// uid 0 under another name is refused later, when the account is looked up.
func checkRunAsNames(names []string) error {
	for _, name := range names {
		if !userNameRe.MatchString(name) {
			return fmt.Errorf("%q is not a valid user name", name)
		}
		if name == "root" {
			return errors.New("root cannot be a run-as account")
		}
	}
	return nil
}

// runAsState is what setupRunAs found: the accounts the agent may switch to, and the
// two programs it needs to do it.
var runAsState struct {
	mu       sync.RWMutex
	accounts []string // passed every check and the sudo probe
	docker   []string // the part of accounts that is in the docker group
	sudo     string   // absolute path of sudo
	exe      string   // absolute path of this program, as sudoers names it
}

// Variables only so a test can stand in for the real system.
var (
	ownUID           = os.Getuid
	lookPath         = exec.LookPath
	checkOwnedByRoot = rootOwnedAndPrivate
	userGroupNames   = groupNamesOf
	probeAccount     = probeWithSudo
	agentName        = agentUser // the name of the account this agent runs as
)

// setupRunAs decides which of the requested accounts can really be used, once, when the
// agent starts. Anything that is not right turns an account (or all of them) off and
// says why in the log: the dashboard then simply does not offer it. It never fails the
// agent, because an agent that cannot do run-as is still a good agent.
func setupRunAs(requested []string) {
	setRunAsState(nil, nil, "", "")
	if len(requested) == 0 {
		return
	}

	exe, err := executable()
	if err != nil {
		slog.Warn("run-as is off: cannot find this program", "err", err)
		return
	}
	// R4 of D-73: sudoers lets the agent's account run this one file as the app
	// accounts. If the agent's account could replace the file, or the folder it is in,
	// it could run anything as them. So both must belong to root and not be writable by
	// anyone else, or run-as stays off.
	for _, p := range []string{exe, filepath.Dir(exe)} {
		if err := checkOwnedByRoot(p); err != nil {
			slog.Warn("run-as is off: the agent program must belong to root, and so must its folder, and neither may be writable by others",
				"path", p, "why", err)
			return
		}
	}
	sudo, err := lookPath("sudo")
	if err != nil {
		slog.Warn("run-as is off: sudo was not found", "err", err)
		return
	}

	var accounts, docker []string
	for _, name := range requested {
		inDocker, isAdmin, err := checkRunAsAccount(name)
		if err != nil {
			slog.Warn("run-as account refused", "account", name, "why", err)
			continue
		}
		if isAdmin {
			slog.Warn("run-as account may use sudo, allowed because the agent's own account may too (D-76)", "account", name)
		}
		if err := probeAccount(sudo, exe, name); err != nil {
			slog.Warn("run-as account is not usable: no sudo rule for it?", "account", name, "why", err)
			continue
		}
		accounts = append(accounts, name)
		if inDocker {
			docker = append(docker, name)
			slog.Warn("run-as account is in the docker group, which is root on this machine by another road", "account", name)
		}
	}
	setRunAsState(accounts, docker, sudo, exe)
	slog.Info("run-as ready", "accounts", accounts)
}

func setRunAsState(accounts, docker []string, sudo, exe string) {
	runAsState.mu.Lock()
	defer runAsState.mu.Unlock()
	runAsState.accounts, runAsState.docker, runAsState.sudo, runAsState.exe = accounts, docker, sudo, exe
}

// checkRunAsAccount is the agent's own look at an account, when it starts: see
// checkRunAsAccountFor, with the agent's own account being the one this process runs as.
func checkRunAsAccount(name string) (inDocker, isAdmin bool, err error) {
	agentAdmin := false
	if me, lookErr := lookupUser(agentName()); lookErr == nil {
		if groups, groupErr := userGroupNames(me); groupErr == nil {
			agentAdmin = inRootGroup(groups)
		}
	}
	return checkRunAsAccountFor(name, ownUID(), agentAdmin)
}

// inRootGroup says whether any of the groups makes an account root by another road: the
// accounts that may use sudo.
func inRootGroup(groups []string) bool {
	for _, g := range groups {
		switch g {
		case "sudo", "wheel", "admin":
			return true
		}
	}
	return false
}

// checkRunAsAccountFor is the look at an account that both the agent (when it starts) and
// `headnode add` (before it writes anything) take: root (uid 0, whatever it is called) and
// the agent's own account (agentUID) are refused, and so is an account that may use sudo, with
// one exception: when the agent's own account may use sudo too (agentAdmin), allowing it
// gives nothing away, because whoever controls the agent's account is already as good as
// root, so the account is allowed and isAdmin says so, to be shown as a warning (D-76). It
// still asks its own password for sudo. docker is not refused, it is reported (inDocker).
// agentUID and agentAdmin are parameters because `headnode add` runs as root, and the
// agent's account is the one named in its service unit.
func checkRunAsAccountFor(name string, agentUID int, agentAdmin bool) (inDocker, isAdmin bool, err error) {
	account, err := lookupUser(name)
	if err != nil {
		return false, false, errors.New("the account does not exist")
	}
	uid, err := strconv.Atoi(account.Uid)
	if err != nil {
		return false, false, errors.New("cannot read the account's uid")
	}
	if uid == 0 {
		return false, false, errors.New("uid 0 is root")
	}
	if uid == agentUID {
		return false, false, errors.New("that is the agent's own account")
	}
	groups, err := userGroupNames(account)
	if err != nil {
		// Not knowing is not a reason to allow it.
		return false, false, fmt.Errorf("read the account's groups: %w", err)
	}
	for _, g := range groups {
		switch g {
		case "sudo", "wheel", "admin":
			if !agentAdmin {
				return false, false, fmt.Errorf("the account is in the %q group, which is root by another road, "+
					"and the agent's own account is not: allowing it would give whoever controls the agent root", g)
			}
			isAdmin = true
		case "docker":
			inDocker = true
		}
	}
	return inDocker, isAdmin, nil
}

// groupNamesOf lists the names of the groups an account is in.
func groupNamesOf(account *user.User) ([]string, error) {
	ids, err := account.GroupIds()
	if err != nil {
		return nil, err
	}
	var names []string
	for _, id := range ids {
		if g, err := user.LookupGroupId(id); err == nil {
			names = append(names, g.Name)
		} // a group id with no name cannot be one of the groups checked for
	}
	return names, nil
}

// probeWithSudo is the proof that the sudoers rule is there and works: -n means "never
// ask for a password", so a missing rule fails at once instead of waiting for one.
func probeWithSudo(sudo, exe, name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, sudo, "-n", "-u", name, "--", exe, "helper", "ping").Output()
	if err != nil {
		return fmt.Errorf("sudo -n -u %s: %w", name, err)
	}
	if strings.TrimSpace(string(out)) != "ok" {
		return errors.New("the helper did not answer ok")
	}
	return nil
}

// runAsAllowed says whether the agent may act as name right now.
func runAsAllowed(name string) bool {
	runAsState.mu.RLock()
	defer runAsState.mu.RUnlock()
	for _, a := range runAsState.accounts {
		if a == name {
			return true
		}
	}
	return false
}

// runAsHello is what hello says about this (D-73): the agent's own account, the
// accounts it can act as, and which of those are in the docker group.
func runAsHello() (self string, accounts, docker []string) {
	runAsState.mu.RLock()
	defer runAsState.mu.RUnlock()
	return agentUser(), append([]string(nil), runAsState.accounts...), append([]string(nil), runAsState.docker...)
}

// helperCmd builds the command that runs `helper args...` as the account name. Any name
// that is not on the list that passed setupRunAs is refused here, whatever asked for it,
// and the arguments are always separate: no shell is involved (CLAUDE.md).
//
// The environment is nearly empty on purpose: sudo throws the caller's away anyway
// (env_reset), and what the helper needs it works out from the account itself.
func helperCmd(name string, args ...string) (*exec.Cmd, error) {
	if !runAsAllowed(name) {
		return nil, fmt.Errorf("this host does not allow running as %q", name)
	}
	runAsState.mu.RLock()
	sudo, exe := runAsState.sudo, runAsState.exe
	runAsState.mu.RUnlock()

	argv := append([]string{"-n", "-u", name, "--", exe, "helper"}, args...)
	cmd := exec.Command(sudo, argv...)
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin"}
	if lang := os.Getenv("LANG"); lang != "" {
		cmd.Env = append(cmd.Env, "LANG="+lang) // sudo keeps it: the terminal then speaks UTF-8
	}
	cmd.Dir = "/" // the agent's home is not the app account's to enter
	return cmd, nil
}
