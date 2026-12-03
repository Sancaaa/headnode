package protocol

import (
	"regexp"
	"strings"
)

// ---------------------------------------------------------------- Services (M16, D-82)

// serviceNameRe is the text a service is named by, without ".service": the characters systemd
// allows in a service's name, starting with a letter or a digit so that a name can never look
// like an option. The backslash is there because systemd writes a space or a dash of a path as
// `\x2d`.
var serviceNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9:_.@\\-]*$`)

// ValidServiceName says whether name is the name of one service the Services tab may touch: the
// pattern above, at most 200 characters, no ".service" ending (the agent adds it, so that only a
// service is ever named, never a mount or a socket) and not a template (`name@.service`, which
// nothing runs under; an instance such as `getty@tty1` is fine). The agent, which acts on a name,
// and the server, which stores the watched ones, both ask this, so they cannot disagree.
func ValidServiceName(name string) bool {
	return len(name) <= 200 && serviceNameRe.MatchString(name) &&
		!strings.HasSuffix(name, ".service") && !strings.Contains(name, "@.") && !strings.HasSuffix(name, "@")
}

// KindServices is the Services tab's session (docs/protocol.md §4): JSON requests and
// answers in text frames, like a docker session. It needs the role of a shell, like the
// Docker tab: the unit list and the logs say what runs on the host and what it prints.
const KindServices = "services"

// The operations of a services session. The first group only reads; the second changes
// something, and every one of those is reported as a ServiceChange. The agent does the
// second group only when it runs as root (D-82).
const (
	ServicesOpList   = "list"
	ServicesOpStatus = "status"
	ServicesOpLogs   = "logs"

	ServicesOpStart   = "start"
	ServicesOpStop    = "stop"
	ServicesOpRestart = "restart"
)

// IsServicesChange says whether an operation of a services session changes something (and
// so is reported and audited). The server uses it on what an agent reports, the agent on
// what it ran.
func IsServicesChange(op string) bool {
	switch op {
	case ServicesOpStart, ServicesOpStop, ServicesOpRestart:
		return true
	}
	return false
}

// ServicesRequest is one request. Which fields are used depends on Op. A unit is named
// without the ".service" ending.
type ServicesRequest struct {
	ID   int64  `json:"id"`
	Op   string `json:"op"`
	Unit string `json:"unit,omitempty"` // status, logs, start, stop, restart
	Tail int    `json:"tail,omitempty"` // logs: how many lines, 1 to 2000 (default 200)
}

// Service is one line of the list: a service unit as systemd knows it.
type Service struct {
	Name        string `json:"name"` // without ".service"
	Description string `json:"description"`
	Load        string `json:"load"`    // loaded, not-found, masked, ...
	Active      string `json:"active"`  // active, inactive, failed, activating, ...
	Sub         string `json:"sub"`     // running, exited, dead, failed, ...
	Enabled     string `json:"enabled"` // the unit file's state: enabled, disabled, static, masked, ... ("" when unknown)
}

// ServiceStatus is `systemctl show` of one unit, in the words the page shows.
type ServiceStatus struct {
	Service
	Since    string `json:"since"`     // when it entered its state, as systemd prints it ("" when never)
	MainPID  int    `json:"main_pid"`  // 0 when none
	Memory   uint64 `json:"memory"`    // bytes; 0 when systemd does not account for it
	UnitFile string `json:"unit_file"` // the path of the unit file
}

// ServicesResponse is one answer. It carries the same ID as its request.
type ServicesResponse struct {
	ID      int64  `json:"id"`
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	Command string `json:"command,omitempty"` // the command line of what was done or tried, for the page to show

	Services  []Service      `json:"services,omitempty"`  // list
	Status    *ServiceStatus `json:"status,omitempty"`    // status
	Logs      string         `json:"logs,omitempty"`      // logs
	Truncated bool           `json:"truncated,omitempty"` // logs: the beginning was cut
}

// TypeServiceChange is what the agent reports, on the control connection, after it tried to
// start, stop or restart a unit, the system's refusals included. It plays the part
// docker_change plays for the Docker tab (D-70): the relay does not read the session, so the
// agent is the one that knows what was asked and what systemd answered. It says WHAT happened
// and never WHO did it: the server finds the person from SessionID.
const TypeServiceChange = "service_change"

// ServiceChange says what one change did.
type ServiceChange struct {
	SessionID string `json:"session_id"`
	Op        string `json:"op"`
	Unit      string `json:"unit"`
	Command   string `json:"command"`
	OK        bool   `json:"ok"`
	Error     string `json:"error,omitempty"`
}

// TypeWatchSet is server -> agent: the units this host's owner wants watched (D-82). The
// agent keeps the list in memory only, and the server sends it again after every connection;
// the next heartbeats carry the state of each unit in Heartbeat.Units. There is no reply.
const TypeWatchSet = "watch_set"

// WatchSet is the body of watch_set: the unit names, without ".service". The whole list is
// replaced each time; an empty one stops watching.
type WatchSet struct {
	Units []string `json:"units"`
}

// MaxWatched is how many units one host may watch.
const MaxWatched = 50
