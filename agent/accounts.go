package agent

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// `sudo headnode add app1`, `sudo headnode remove app1`, `headnode user` (M13, D-74):
// root says, on the host, which app accounts the dashboard may act as. This is where that
// is decided and written, not when the agent is installed: adding the second app account
// of a host is something done later and on its own, so it has its own command.
//
// Whoever can become root on the host can run these, and that is the point: the list is
// root's policy, and nothing that talks to the dashboard can change it. Two things keep
// the agent's own account from doing it: the sudoers rule names only `helper`, never this
// command, and the unit and the rule are files only root can write.

var (
	errNoService = errors.New("the agent is not installed as a service on this machine: run the install command from the dashboard first")

	errNotRootAccounts = errors.New("this changes which accounts the dashboard may act as on this machine, which is for root to decide: run it with sudo")
)

// checkSudoers asks visudo whether a sudoers file is well formed. A broken file in
// /etc/sudoers.d takes sudo away from everybody on the machine, so a rule is never put in
// place before this says it is fine. A variable only so a test can stand in for visudo.
var checkSudoers = func(file string) error {
	out, err := exec.Command("visudo", "-cf", file).CombinedOutput() // separate arguments, never a shell
	if err != nil {
		return fmt.Errorf("visudo -cf: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// unitSettings is what is read back from the installed service unit: the settings that
// `headnode add` must keep when it writes the unit again.
type unitSettings struct {
	exe    string   // the agent program, as ExecStart names it (and as sudoers must)
	config string   // the credentials file
	user   string   // the account the agent runs as; "" when the unit has no User= line (root)
	runAs  []string // the accounts of -run-as
	// the services of -service-control (M17, D-93): the ones a non-root agent may change through sudo
	services []string
}

// readUnit reads the unit install wrote. errNoService when there is none.
func readUnit() (unitSettings, error) {
	data, err := os.ReadFile(unitPath())
	if errors.Is(err, os.ErrNotExist) {
		return unitSettings{}, errNoService
	}
	if err != nil {
		return unitSettings{}, err
	}
	return parseUnit(string(data))
}

// parseUnit reads the few lines of the unit that unitFile writes. It does not try to
// understand a unit in general: only the ExecStart line (program, -config, -run-as) and
// the User line, in the form this program writes them.
func parseUnit(text string) (unitSettings, error) {
	var unit unitSettings
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "User="):
			unit.user = strings.TrimPrefix(line, "User=")
		case strings.HasPrefix(line, "ExecStart="):
			fields := strings.Fields(strings.TrimPrefix(line, "ExecStart="))
			if len(fields) > 0 {
				unit.exe = fields[0]
			}
			for i := 1; i+1 < len(fields); i++ {
				switch fields[i] {
				case "-config":
					unit.config = fields[i+1]
				case "-run-as":
					list, err := ParseRunAs(fields[i+1])
					if err != nil {
						return unitSettings{}, fmt.Errorf("the -run-as list of %s: %w", unitPath(), err)
					}
					unit.runAs = list
				case "-service-control":
					list, err := ParseServiceControl(fields[i+1])
					if err != nil {
						return unitSettings{}, fmt.Errorf("the -service-control list of %s: %w", unitPath(), err)
					}
					unit.services = list
				}
			}
		}
	}
	if unit.exe == "" || unit.config == "" {
		return unitSettings{}, fmt.Errorf("%s is not a unit this program wrote (no ExecStart with -config): install the agent again", unitPath())
	}
	return unit, nil
}

// writeSudoersRule puts the rule that lets agentUser run THIS PROGRAM, in helper mode, as
// the given accounts, and nothing else; with no accounts it removes the rule. The rule is
// the same two lines the installer used to write (D-73). It is written to a file next to
// its place (sudo ignores a name with a dot, so a half written file is never read),
// checked with visudo, and moved in with the right owner and mode.
func writeSudoersRule(exe, agentUser string, accounts []string) error {
	if len(accounts) == 0 {
		if err := os.Remove(sudoersFile); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", sudoersFile, err)
		}
		return nil
	}
	if agentUser == "" || agentUser == "root" {
		return errors.New("the agent runs as root, which has no other account to switch from: " +
			"run the install command again with --user NAME for an account that is not root")
	}
	if !userNameRe.MatchString(agentUser) {
		return fmt.Errorf("%q is not a valid user name", agentUser)
	}
	if err := checkRunAsNames(accounts); err != nil {
		return err
	}
	// The path goes into a line sudo reads: nothing in it may mean something to sudo.
	if !filepath.IsAbs(exe) || strings.ContainsAny(exe, " \t\r\n\"'\\%$,:=#!*?[]()") {
		return fmt.Errorf("the agent program %q has a character that cannot go into a sudoers rule", exe)
	}
	if _, err := lookPath("sudo"); err != nil {
		return errors.New("run-as needs sudo, and it is not installed on this machine (for example: apt install sudo)")
	}

	rule := "Defaults!" + exe + " !requiretty\n" +
		agentUser + " ALL=(" + strings.Join(accounts, ",") + ") NOPASSWD: " + exe + " helper *\n"
	return installSudoersFile(sudoersFile, rule)
}

// installSudoersFile puts a sudoers rule in place safely. It is written to a file next to its
// place (sudo ignores a name with a dot, so a half written file is never read), checked with
// visudo, and moved in with the right owner and mode.
func installSudoersFile(dest, rule string) error {
	tmp := dest + ".new." + strconv.Itoa(os.Getpid())
	// Closed to everyone but root while it is written.
	if err := os.WriteFile(tmp, []byte(rule), 0o600); err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}
	defer os.Remove(tmp) // after the rename there is nothing to remove, which is fine
	if err := checkSudoers(tmp); err != nil {
		return fmt.Errorf("the sudoers rule did not pass visudo, so nothing was changed: %w", err)
	}
	if err := chownFile(tmp, 0, 0); err != nil {
		return fmt.Errorf("give %s to root: %w", tmp, err)
	}
	if err := os.Chmod(tmp, 0o440); err != nil {
		return err
	}
	if err := os.Rename(tmp, dest); err != nil {
		return fmt.Errorf("put %s in place: %w", dest, err)
	}
	return nil
}

// writeUnitAndRestart puts the unit text in place and restarts the agent to pick it up: what
// `add`, `remove`, `allow-service` and `deny-service` all end with.
func writeUnitAndRestart(text string) error {
	if err := os.WriteFile(unitPath(), []byte(text), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", unitPath(), err)
	}
	for _, args := range [][]string{{"daemon-reload"}, {"restart", serviceName}} {
		if err := systemctl(args...); err != nil {
			return err
		}
	}
	return nil
}

// forChange is what add and remove both start with: root, and an installed service.
func forChange() (unitSettings, error) {
	if !isRoot() {
		return unitSettings{}, errNotRootAccounts
	}
	return readUnit()
}

// AddRunAs is `sudo headnode add NAME...`. Every name is checked before anything is
// written, so one bad name changes nothing.
func AddRunAs(names []string, out io.Writer) error {
	if len(names) == 0 {
		return errors.New("give the account to add, for example: sudo headnode add app1")
	}
	unit, err := forChange()
	if err != nil {
		return err
	}
	if err := checkRunAsNames(names); err != nil {
		return err
	}
	// The agent's own account is the one the unit names, not the one root is running as.
	if unit.user == "" || unit.user == "root" {
		return errors.New("the agent runs as root, which has no other account to switch from: " +
			"run the install command again with --user NAME for an account that is not root")
	}
	agent, err := lookupUser(unit.user)
	if err != nil {
		return fmt.Errorf("the account the agent runs as, %q, does not exist on this machine", unit.user)
	}
	agentUID, err := strconv.Atoi(agent.Uid)
	if err != nil {
		return fmt.Errorf("cannot read the account of %q", unit.user)
	}

	// An account that may use sudo is only allowed when the agent's own account may too (D-76).
	agentAdmin := false
	if groups, err := userGroupNames(agent); err == nil {
		agentAdmin = inRootGroup(groups)
	}

	list := slices.Clone(unit.runAs)
	for _, name := range names {
		if slices.Contains(list, name) {
			fmt.Fprintf(out, "%s is already in the list.\n", name)
			continue
		}
		inDocker, isAdmin, err := checkRunAsAccountFor(name, agentUID, agentAdmin)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if isAdmin {
			fmt.Fprintf(out, "WARNING: %s may use sudo. It is allowed because %s may too, so this adds no power for whoever controls the agent; "+
				"sudo as %s still asks for %s's own password.\n", name, unit.user, name, name)
		}
		if inDocker {
			fmt.Fprintf(out, "WARNING: %s is in the docker group, which is root on this machine by another road.\n", name)
		}
		list = append(list, name)
	}
	if slices.Equal(list, unit.runAs) {
		return nil // nothing new: no rule to write, and no reason to restart the agent
	}
	return applyRunAs(out, unit, list)
}

// RemoveRunAs is `sudo headnode remove NAME...`.
func RemoveRunAs(names []string, out io.Writer) error {
	if len(names) == 0 {
		return errors.New("give the account to remove, for example: sudo headnode remove app1")
	}
	unit, err := forChange()
	if err != nil {
		return err
	}
	var list []string
	for _, kept := range unit.runAs {
		if !slices.Contains(names, kept) {
			list = append(list, kept)
		}
	}
	for _, name := range names {
		if !slices.Contains(unit.runAs, name) {
			return fmt.Errorf("%s is not in the list (%s)", name, listText(unit.runAs))
		}
	}
	return applyRunAs(out, unit, list)
}

// ListRunAs is `headnode user`. It shows the list in the unit, which is what root
// chose; which of them work is in the agent's log, because that needs sudo to be tried.
func ListRunAs(out io.Writer) error {
	unit, err := readUnit()
	if err != nil {
		return err
	}
	who := unit.user
	if who == "" {
		who = "root"
	}
	if len(unit.runAs) == 0 {
		fmt.Fprintf(out, "The agent runs as %s and no other account can be acted as.\nAdd one with: sudo headnode add NAME\n", who)
		return nil
	}
	fmt.Fprintf(out, "%s can act as: %s\n", who, strings.Join(unit.runAs, ", "))
	fmt.Fprintln(out, "Which of them work is in the agent's log: journalctl -u headnode-agent | grep run-as")
	return nil
}

func listText(list []string) string {
	if len(list) == 0 {
		return "the list is empty"
	}
	return strings.Join(list, ", ")
}

// applyRunAs makes list the accounts of the host: the sudoers rule first, then the unit,
// then a restart, because the agent tries every account once when it starts. A rule that
// is not accepted stops everything before the unit is touched.
func applyRunAs(out io.Writer, unit unitSettings, list []string) error {
	if err := writeSudoersRule(unit.exe, unit.user, list); err != nil {
		return err
	}
	// The unit is written again from what was read, the way install writes it, so a line
	// somebody added to it by hand is not kept.
	next := unit
	next.runAs = list // the services of the unit stay as they were
	text, err := unitFileFor(next)
	if err != nil {
		return err
	}
	if err := writeUnitAndRestart(text); err != nil {
		return err
	}

	if len(list) == 0 {
		fmt.Fprintln(out, "Run as is off: no account is left, and the sudoers rule was removed.")
	} else {
		fmt.Fprintf(out, "%s can act as: %s\n", unit.user, strings.Join(list, ", "))
	}
	fmt.Fprintln(out, "The agent was restarted to pick this up: terminals and transfers running right now ended,")
	fmt.Fprintln(out, "and the host is back in the dashboard in a few seconds.")
	// The agent turns run-as off by itself unless these belong to root: say so now, not
	// only in its log.
	for _, p := range []string{unit.exe, filepath.Dir(unit.exe)} {
		if err := checkOwnedByRoot(p); err != nil {
			fmt.Fprintf(out, "WARNING: %s is not safe for run-as (%v). The agent keeps run-as off until it belongs to root and nobody else can write to it.\n", p, err)
			break
		}
	}
	return nil
}
