package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"headnode/protocol"
)

// Changing services without root (M17, D-93). A non-root agent (the usual one, D-48) can only
// look at services. `sudo headnode allow-service caddy` lets root say, on the host and one
// service at a time, that the dashboard may also start, stop and restart that one: it writes a
// sudoers rule with the exact commands, puts the names on the unit (`-service-control`) and
// restarts the agent, the way `sudo headnode add` does for run-as accounts (D-74).
//
// Three things have to agree before a change runs: the server (the person has the role of a
// shell, only a courtesy here), this file (the service is in the unit's list and passed a sudo
// probe) and sudo (the rule, which names each command with its arguments and nothing else).
// Whoever can become root can run the commands below, and nothing that talks to the dashboard can.

// serviceControlNameRe is stricter than protocol.ValidServiceName: these names go into a sudoers
// line, where `:`, `,`, `=` and a backslash mean something and `*`, `?` and `[` are wildcards.
var serviceControlNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.@-]*$`)

// The most services one host can allow, as many as it can watch.
const maxServiceControl = protocol.MaxWatched

var errNotRootServices = errors.New("this decides which services the dashboard may start, stop and restart on this machine, which is for root to decide: run it with sudo")

// Variables only so a test can stand in for the real system.
var (
	realPath            = filepath.EvalSymlinks
	probeServiceControl = probeWithSudoList
	unitLoadState       = loadStateOf
)

// ParseServiceControl reads the value of the -service-control flag: a comma separated list of
// service names. "" and "none" mean no services.
func ParseServiceControl(list string) ([]string, error) {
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
	if err := checkServiceControlNames(names); err != nil {
		return nil, err
	}
	return names, nil
}

// checkServiceControlNames refuses anything that is not safe to put in a sudoers rule, and the
// agent's own unit: stopping it cuts the host off, and a restart kills the call that asked.
func checkServiceControlNames(names []string) error {
	if len(names) > maxServiceControl {
		return fmt.Errorf("a host may allow at most %d services", maxServiceControl)
	}
	for _, name := range names {
		if !protocol.ValidServiceName(name) || !serviceControlNameRe.MatchString(name) {
			return fmt.Errorf("%q cannot be allowed: give the name of one service without .service, using only letters, digits and _ . @ -", name)
		}
		if name == serviceName {
			return fmt.Errorf("%s is the agent itself: the dashboard can never stop or restart it", name)
		}
	}
	return nil
}

// systemctlPath is where systemctl really is, links followed. The sudoers rule and the agent's
// own call both use this function, so the two strings sudo compares are the same.
func systemctlPath() (string, error) {
	p, err := lookPath("systemctl")
	if err != nil {
		return "", errors.New("systemctl was not found on this machine")
	}
	return realPath(p)
}

// servicesRule is the sudoers text: for each service, the three commands and no others, with
// the arguments spelled out (sudo matches them one by one, so there is no wildcard). The agent's
// account is not asked for a terminal, because the agent has none.
func servicesRule(ctl, agentUser string, units []string) string {
	var b strings.Builder
	b.WriteString("Defaults:" + agentUser + " !requiretty\n")
	for _, name := range units {
		var commands []string
		for _, op := range []string{protocol.ServicesOpStart, protocol.ServicesOpStop, protocol.ServicesOpRestart} {
			commands = append(commands, ctl+" "+op+" "+name+".service")
		}
		b.WriteString(agentUser + " ALL=(root) NOPASSWD: " + strings.Join(commands, ", ") + "\n")
	}
	return b.String()
}

// writeServicesSudoersRule puts the rule for these services in place, or removes it when there
// are none. It is checked with visudo before it is moved in, like the run-as rule.
func writeServicesSudoersRule(agentUser string, units []string) error {
	if len(units) == 0 {
		if err := os.Remove(servicesSudoersFile); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", servicesSudoersFile, err)
		}
		return nil
	}
	if agentUser == "" || agentUser == "root" {
		return errors.New("the agent runs as root, which can change every service already: there is nothing to allow")
	}
	if !userNameRe.MatchString(agentUser) {
		return fmt.Errorf("%q is not a valid user name", agentUser)
	}
	if err := checkServiceControlNames(units); err != nil {
		return err
	}
	if _, err := lookPath("sudo"); err != nil {
		return errors.New("this needs sudo, and it is not installed on this machine (for example: apt install sudo)")
	}
	ctl, err := systemctlPath()
	if err != nil {
		return err
	}
	// The path goes into a line sudo reads: nothing in it may mean something to sudo.
	if !filepath.IsAbs(ctl) || strings.ContainsAny(ctl, " \t\r\n\"'\\%$,:=#!*?[]()") {
		return fmt.Errorf("systemctl at %q has a character that cannot go into a sudoers rule", ctl)
	}
	return installSudoersFile(servicesSudoersFile, servicesRule(ctl, agentUser, units))
}

// loadStateOf asks systemd whether it knows a service: "loaded", "not-found", "masked"...
func loadStateOf(name string) (string, error) {
	out, err := exec.Command("systemctl", "show", "--property=LoadState", "--value", name+".service").Output() // separate arguments
	return strings.TrimSpace(string(out)), err
}

// forServiceChange is what allow-service and deny-service start with: root, and an installed service.
func forServiceChange() (unitSettings, error) {
	if !isRoot() {
		return unitSettings{}, errNotRootServices
	}
	return readUnit()
}

// AllowServices is `sudo headnode allow-service NAME...`. Every name is checked before anything
// is written, so one bad name changes nothing.
func AllowServices(names []string, out io.Writer) error {
	if len(names) == 0 {
		return errors.New("give the service to allow, for example: sudo headnode allow-service caddy")
	}
	unit, err := forServiceChange()
	if err != nil {
		return err
	}
	if err := checkServiceControlNames(names); err != nil {
		return err
	}
	// The agent's own account is the one the unit names, not the one root is running as.
	if unit.user == "" || unit.user == "root" {
		return errors.New("the agent runs as root, which can change every service already: there is nothing to allow")
	}
	if _, err := lookupUser(unit.user); err != nil {
		return fmt.Errorf("the account the agent runs as, %q, does not exist on this machine", unit.user)
	}

	list := slices.Clone(unit.services)
	for _, name := range names {
		if slices.Contains(list, name) {
			fmt.Fprintf(out, "%s is already in the list.\n", name)
			continue
		}
		// A typo is caught here, not at the first click on a button that would never work.
		state, err := unitLoadState(name)
		if err != nil {
			return fmt.Errorf("%s: cannot ask systemd about it: %w", name, err)
		}
		if state == "not-found" {
			return fmt.Errorf("%s: systemd has no service by that name (see: systemctl list-unit-files --type=service)", name)
		}
		list = append(list, name)
	}
	slices.Sort(list)
	if len(list) > maxServiceControl {
		return fmt.Errorf("a host may allow at most %d services", maxServiceControl)
	}
	if slices.Equal(list, unit.services) {
		return nil // nothing new: no rule to write, and no reason to restart the agent
	}
	return applyServiceControl(out, unit, list)
}

// DenyServices is `sudo headnode deny-service NAME...`.
func DenyServices(names []string, out io.Writer) error {
	if len(names) == 0 {
		return errors.New("give the service to take away, for example: sudo headnode deny-service caddy")
	}
	unit, err := forServiceChange()
	if err != nil {
		return err
	}
	for _, name := range names {
		if !slices.Contains(unit.services, name) {
			return fmt.Errorf("%s is not in the list (%s)", name, listText(unit.services))
		}
	}
	var list []string
	for _, kept := range unit.services {
		if !slices.Contains(names, kept) {
			list = append(list, kept)
		}
	}
	return applyServiceControl(out, unit, list)
}

// ListServiceControl is `headnode allowed-services`. It shows the list in the unit, which is what
// root chose; which of them work is in the agent's log, because that needs sudo to be tried.
func ListServiceControl(out io.Writer) error {
	unit, err := readUnit()
	if err != nil {
		return err
	}
	who := unit.user
	if who == "" {
		who = "root"
	}
	if who == "root" {
		fmt.Fprintln(out, "The agent runs as root, so the dashboard can change every service already.")
		return nil
	}
	if len(unit.services) == 0 {
		fmt.Fprintf(out, "The agent runs as %s and the dashboard can only look at services.\nAllow one with: sudo headnode allow-service NAME\n", who)
		return nil
	}
	fmt.Fprintf(out, "%s can start, stop and restart as root: %s\n", who, strings.Join(unit.services, ", "))
	fmt.Fprintln(out, "Which of them work is in the agent's log: journalctl -u headnode-agent | grep service-control")
	return nil
}

// applyServiceControl makes list the services of the host: the sudoers rule first, then the
// unit, then a restart, because the agent probes every service once when it starts. A rule that
// is not accepted stops everything before the unit is touched.
func applyServiceControl(out io.Writer, unit unitSettings, list []string) error {
	if err := writeServicesSudoersRule(unit.user, list); err != nil {
		return err
	}
	next := unit
	next.services = list // the run-as accounts of the unit stay as they were
	text, err := unitFileFor(next)
	if err != nil {
		return err
	}
	if err := writeUnitAndRestart(text); err != nil {
		return err
	}

	if len(list) == 0 {
		fmt.Fprintln(out, "No service is left: the sudoers rule was removed, and the dashboard can only look at services here.")
	} else {
		fmt.Fprintf(out, "%s can start, stop and restart as root: %s\n", unit.user, strings.Join(list, ", "))
		fmt.Fprintf(out, "WARNING: that is root's power over these services for anyone who controls the account %s, with or without the dashboard.\n", unit.user)
	}
	fmt.Fprintln(out, "The agent was restarted to pick this up: terminals and transfers running right now ended,")
	fmt.Fprintln(out, "and the host is back in the dashboard in a few seconds.")
	// The agent keeps this off by itself unless systemctl belongs to root: say so now, not only in its log.
	if ctl, err := systemctlPath(); err == nil {
		for _, p := range []string{ctl, filepath.Dir(ctl)} {
			if err := checkOwnedByRoot(p); err != nil {
				fmt.Fprintf(out, "WARNING: %s is not safe for this (%v). The agent keeps it off until it belongs to root and nobody else can write to it.\n", p, err)
				break
			}
		}
	}
	return nil
}

// ------------------------------------------------------------ the agent's side

// serviceControlState is what setupServiceControl found: the services the agent may change
// through sudo, and the two programs it needs to do it.
var serviceControlState struct {
	mu      sync.RWMutex
	units   []string // passed the probe
	sudo    string   // absolute path of sudo
	systemd string   // absolute path of systemctl, as the rule names it
}

func setServiceControlState(units []string, sudo, ctl string) {
	serviceControlState.mu.Lock()
	defer serviceControlState.mu.Unlock()
	serviceControlState.units, serviceControlState.sudo, serviceControlState.systemd = units, sudo, ctl
}

// setupServiceControl decides which of the requested services can really be changed, once, when
// the agent starts. Anything that is not right turns a service (or all of them) off and says why in
// the log: the dashboard then simply does not offer it. It never fails the agent. An agent that is
// root needs no list: it changes every service itself.
func setupServiceControl(requested []string) {
	setServiceControlState(nil, "", "")
	if len(requested) == 0 || !servicesSupported || runningAsRoot() {
		return
	}
	sudo, err := lookPath("sudo")
	if err != nil {
		slog.Warn("service-control is off: sudo was not found", "err", err)
		return
	}
	ctl, err := systemctlPath()
	if err != nil {
		slog.Warn("service-control is off", "err", err)
		return
	}
	// The rule lets this account run that file as root: if the account could replace it, or the
	// folder it is in, it could run anything. So both must belong to root, like run-as's program (D-73).
	for _, p := range []string{ctl, filepath.Dir(ctl)} {
		if err := checkOwnedByRoot(p); err != nil {
			slog.Warn("service-control is off: systemctl must belong to root, and so must its folder, and neither may be writable by others",
				"path", p, "why", err)
			return
		}
	}
	var units []string
	for _, name := range requested {
		if err := probeServiceControl(sudo, ctl, name); err != nil {
			slog.Warn("service-control service is not usable: no sudo rule for it?", "service", name, "why", err)
			continue
		}
		units = append(units, name)
	}
	setServiceControlState(units, sudo, ctl)
	slog.Info("service-control ready", "services", units)
}

// probeWithSudoList only asks sudo whether it would run the command (`sudo -l COMMAND`): nothing
// is started, stopped or restarted. It exits 0 when the rule allows it, without a password.
func probeWithSudoList(sudo, ctl, name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, sudo, "-n", "-l", "--", ctl, protocol.ServicesOpRestart, name+".service").CombinedOutput() // separate arguments
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// serviceControlAllowed says whether the agent may change this service through sudo right now.
func serviceControlAllowed(unit string) bool {
	serviceControlState.mu.RLock()
	defer serviceControlState.mu.RUnlock()
	return slices.Contains(serviceControlState.units, unit)
}

// serviceControlHello is what hello says about this (D-93): only the services that passed the probe.
func serviceControlHello() []string {
	serviceControlState.mu.RLock()
	defer serviceControlState.mu.RUnlock()
	return slices.Clone(serviceControlState.units)
}

// serviceControlPrograms are the sudo and systemctl a change is made with.
func serviceControlPrograms() (sudo, ctl string) {
	serviceControlState.mu.RLock()
	defer serviceControlState.mu.RUnlock()
	return serviceControlState.sudo, serviceControlState.systemd
}
