package agent

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"headnode/protocol"
)

// The parts of the Windows tray icon (M9, D-57) that need no Windows: what the icon
// says, how the agent tells it whether it is connected, and who may switch the
// service. They live here, without a build tag, so they are tested everywhere.

// ---------------------------------------------------------------- what the icon says

// trayView turns what is known about the agent service into the line the menu shows
// and whether the icon is blue (connected) or grey. There is no "off" here (D-60):
// headnode that was exited has no icon. "Stopped" is only what the icon says if the
// service stops while the icon is up (somebody stopped it by hand, or it failed).
func trayView(running, connected bool) (status string, blue bool) {
	switch {
	case running && connected:
		return "Connected to the headnode server", true
	case running:
		return "Running, not connected to the server", false
	default:
		return "Stopped", false
	}
}

// ------------------------------------------------------- the tunnels that start here

// trayTunnelSlots is how many tunnels the menu lists. A menu item cannot be added or removed
// once the icon is up (it can only be hidden), so the rows are made at the start and filled.
const trayTunnelSlots = 5

// trayTunnelRows is what the menu says about the tunnels that start at this host (D-78): one
// row per tunnel, at most slots, and when there are more the last row says how many were left
// out. The result has at most slots rows; the icon hides the ones it does not need.
func trayTunnelRows(lines []string, slots int) []string {
	if len(lines) <= slots {
		return lines
	}
	rows := append([]string{}, lines[:slots-1]...)
	return append(rows, "…and "+strconv.Itoa(len(lines)-(slots-1))+" more")
}

// --------------------------------------------------------- the connection status file

// statusStaleAfter is how old the agent's status may be before the icon stops
// believing "connected". The agent refreshes it with every heartbeat (20 seconds), so
// a status older than this means the agent is stuck or gone, whatever the file says.
const statusStaleAfter = 60 * time.Second

// statusLine is what the agent writes: "connected 1763700000". The icon cannot ask
// the service whether it reached the server, and the credentials file is private, so
// the agent leaves this one line, which holds nothing secret, where every user of the
// machine may read it (status_windows.go).
func statusLine(connected bool, now time.Time) string {
	word := "disconnected"
	if connected {
		word = "connected"
	}
	return word + " " + strconv.FormatInt(now.Unix(), 10) + "\n"
}

// parseStatus reads what statusLine wrote. Anything unreadable, or old, is "not connected".
func parseStatus(text string, now time.Time) bool {
	fields := strings.Fields(text)
	if len(fields) != 2 || fields[0] != "connected" {
		return false
	}
	at, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return false
	}
	return now.Sub(time.Unix(at, 0)) <= statusStaleAfter
}

// ------------------------------------------------------------ whether an update is on offer

// updateView is the label of the icon's Update headnode… item, and whether it can be
// pressed (D-68): only when the server has a newer version than this program. latest is
// what the agent last read from the server (it keeps it in the registry); "" or anything
// that is not a version means it does not know, and then nothing is offered either.
func updateView(current, latest string) (label string, enabled bool) {
	const base = "Update headnode…"
	if _, ok := protocol.ParseVersion(latest); !ok {
		return base + " (no answer from the server yet)", false
	}
	if protocol.VersionOlder(current, latest) {
		return base + " (" + latest + " is available)", true
	}
	return base + " (up to date)", false
}

// --------------------------------------------------------------- how an update went

// updateResultLine is what the update writes for the tray icon (D-67), since it runs
// elevated and with no window and has nobody to say it to: "ok 1763700000", or
// "failed 1763700000 the reason". The reason is one line, and short.
func updateResultLine(err error, now time.Time) string {
	at := strconv.FormatInt(now.Unix(), 10)
	if err == nil {
		return "ok " + at
	}
	reason := strings.Join(strings.Fields(err.Error()), " ") // one line, single spaces
	if len(reason) > 200 {
		reason = reason[:200]
	}
	return "failed " + at + " " + reason
}

// parseUpdateResult reads what updateResultLine wrote. ok is false for a line that is
// not one (nothing written yet, or damaged).
func parseUpdateResult(text string) (failed bool, at time.Time, reason string, ok bool) {
	fields := strings.SplitN(strings.TrimSpace(text), " ", 3)
	if len(fields) < 2 || (fields[0] != "ok" && fields[0] != "failed") {
		return false, time.Time{}, "", false
	}
	seconds, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return false, time.Time{}, "", false
	}
	if len(fields) == 3 {
		reason = fields[2]
	}
	return fields[0] == "failed", time.Unix(seconds, 0), reason, true
}

// -------------------------------------------------------------- who may switch the service

// windowsDefaultServiceDACL is who may do what with a Windows service when nothing
// else is said (the system and administrators: everything; every logged-in user: look,
// and send control codes). SDDL letters: CC query config, DC change config, LC query
// status, SW list dependents, RP start, WP stop, DT pause, LO interrogate, CR user
// control, SD delete, RC read permissions, WD change permissions, WO take ownership.
const windowsDefaultServiceDACL = "D:(A;;CCLCSWRPWPDTLOCRRC;;;SY)(A;;CCDCLCSWRPWPDTLOCRSDRCWDWO;;;BA)(A;;CCLCSWLOCRRC;;;IU)(A;;CCLCSWLOCRRC;;;SU)"

// agentServiceDACL is the Windows default without CR for everyone at the console: a
// control code to the agent turns headnode off or the screen on (D-58), so only the
// account that `service allow` names, and administrators, may send one.
const agentServiceDACL = "D:(A;;CCLCSWRPWPDTLOCRRC;;;SY)(A;;CCDCLCSWRPWPDTLOCRSDRCWDWO;;;BA)(A;;CCLCSWLORC;;;IU)(A;;CCLCSWLORC;;;SU)"

// trayUserRights is what the icon's user may do with the agent's service: look at it,
// start it, and send it the icon's control codes. Never DC (change config): with it,
// a user can point the service at any program, which then runs as LocalSystem (D-58).
// Never WP, SD, WD or WO either: turning off goes through a control code, and the
// user may not delete the service or change who may use it.
const trayUserRights = "CCLCRPLOCRRC"

var sidRe = regexp.MustCompile(`^S-1-[0-9]+(-[0-9]+)+$`)

// validSID says whether text looks like a security identifier ("S-1-5-21-..."). It
// is checked before the text goes into a permission string.
func validSID(text string) bool { return sidRe.MatchString(text) }

// serviceSDDL is the agent's base permissions plus one more rule, for this one user
// (trayUserRights). It is how a person at the machine can switch headnode without
// administrator rights.
func serviceSDDL(sid string) string {
	return agentServiceDACL + "(A;;" + trayUserRights + ";;;" + sid + ")"
}
