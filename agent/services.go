package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"headnode/protocol"
)

// The Services tab (M16, D-82): the host's systemd services, read with `systemctl` and
// `journalctl`. Every command is run with separate arguments and never through a shell
// (CLAUDE.md), and a unit name is checked against a strict pattern before it gets near one.
//
// Starting, stopping and restarting work when the agent runs as root, or, for a non-root agent,
// only for the services root allowed on the host with `sudo headnode allow-service` (M17, D-93,
// servicecontrol.go). The owner first chose to refuse a non-root agent outright (D-82).

// servicesSupported says whether this agent has anything to do with systemd: only Linux. A
// variable, not a constant, so a test on another system can switch it on.
var servicesSupported = runtime.GOOS == "linux"

// systemdRunning says whether this host booted with systemd, the same test as sd_booted().
// A variable so a test can change it.
var systemdRunning = func() bool {
	info, err := os.Stat("/run/systemd/system")
	return err == nil && info.IsDir()
}

// runningAsRoot says whether the agent may change services. A variable so a test can change it.
var runningAsRoot = func() bool { return os.Geteuid() == 0 }

// runCommand runs one program and returns what it printed. It is a variable so that a test can
// answer for systemctl and journalctl without a systemd. The error is only set when the program
// could not run or exited with a failure; stdout and stderr are returned either way, because
// `systemctl is-active` prints its answer and exits 3 when a unit is not active.
var runCommand = func(ctx context.Context, name string, args ...string) (stdout, stderr string, err error) {
	cmd := exec.CommandContext(ctx, name, args...)
	// A fixed language, so that the messages this file looks for are the ones it gets, and no
	// colour codes or pager in what the page shows.
	cmd.Env = append(os.Environ(), "LC_ALL=C", "SYSTEMD_COLORS=0", "SYSTEMD_PAGER=", "SYSTEMD_URLIFY=0")
	// Only the end of each is kept: one byte more than a logs answer may carry says that the
	// beginning was cut; of stderr, the end is where the reason is.
	out := &tailBuffer{max: servicesLogMaxBytes + 1}
	errOut := &tailBuffer{max: composeOutputMax}
	cmd.Stdout, cmd.Stderr = out, errOut
	err = cmd.Run()
	return out.String(), strings.TrimSpace(errOut.String()), err
}

const (
	servicesReadTimeout   = 15 * time.Second
	servicesChangeTimeout = 60 * time.Second
	servicesLogTailMax    = 2000
	servicesLogTailInit   = 200
	servicesLogMaxBytes   = 1 << 20 // what one logs answer may carry
	maxServicesRequests   = 4
)

// checkServiceName refuses anything that is not the name of one service. The rule is the
// protocol's, so that the server, which stores the watched ones, applies the very same one.
func checkServiceName(name string) error {
	if !protocol.ValidServiceName(name) {
		return refuse("unit must be the name of one service, without the .service ending and not a template (name@.service)")
	}
	return nil
}

// ------------------------------------------------------------ the session

// runServices serves a Services tab's session: one JSON request per text frame, one answer
// each with the same id, like a Docker session (protocol.md §4). report is told about every
// change that was tried; it may be nil.
func runServices(ctx context.Context, conn *websocket.Conn, report func(protocol.ServiceChange)) error {
	session := &servicesSession{report: report}
	slog.Info("services session started")

	slots := make(chan struct{}, maxServicesRequests)
	for {
		kind, data, err := conn.Read(ctx)
		if err != nil {
			return nil // the browser left, or the agent is stopping: a normal end
		}
		if kind != websocket.MessageText {
			continue
		}
		slots <- struct{}{}
		go func() {
			defer func() { <-slots }()
			reply, err := json.Marshal(session.handle(ctx, data))
			if err != nil {
				slog.Warn("could not encode a services answer", "err", err)
				return
			}
			writeCtx, cancel := context.WithTimeout(ctx, writeTimeout)
			defer cancel()
			if err := conn.Write(writeCtx, websocket.MessageText, reply); err != nil {
				slog.Debug("could not send a services answer", "err", err)
			}
		}()
	}
}

// serviceReporter returns the function a services session calls for every change: it adds the
// session id, so the server can find the person the session was opened for, and sends the
// report on the control connection, as dockerReporter does. A report that cannot be sent is
// logged and dropped.
func serviceReporter(ctx context.Context, control *websocket.Conn, sessionID string) func(protocol.ServiceChange) {
	return func(change protocol.ServiceChange) {
		change.SessionID = sessionID
		if err := send(ctx, control, protocol.TypeServiceChange, change); err != nil {
			slog.Warn("could not report a service change", "session", sessionID, "op", change.Op, "err", err)
		}
	}
}

type servicesSession struct {
	report func(protocol.ServiceChange)
}

// handle decodes one request and returns its answer. It never fails: an error becomes
// {"ok":false,"error":"..."} for that request, so one bad request cannot end the session. A
// change that was tried is reported, systemd's refusal included; one that was refused before
// systemd was asked is not (nothing was attempted).
func (s *servicesSession) handle(ctx context.Context, data []byte) protocol.ServicesResponse {
	var req protocol.ServicesRequest
	if err := json.Unmarshal(data, &req); err != nil {
		return protocol.ServicesResponse{Error: "invalid request"}
	}
	resp, err := s.run(ctx, &req)
	if err != nil {
		resp = protocol.ServicesResponse{Command: resp.Command, Error: err.Error()}
	} else {
		resp.OK = true
	}
	resp.ID = req.ID
	var refusal *refusedError
	if s.report != nil && protocol.IsServicesChange(req.Op) && !errors.As(err, &refusal) {
		s.report(protocol.ServiceChange{Op: req.Op, Unit: req.Unit, Command: resp.Command, OK: err == nil, Error: resp.Error})
	}
	return resp
}

// run checks one request and does it. The answer carries the command even when the error is
// not nil.
func (s *servicesSession) run(ctx context.Context, req *protocol.ServicesRequest) (protocol.ServicesResponse, error) {
	var resp protocol.ServicesResponse
	if !servicesSupported {
		return resp, refuse("services are only supported on Linux")
	}
	switch req.Op {
	case protocol.ServicesOpList:
		resp.Command = "systemctl list-units --type=service --all"
	case protocol.ServicesOpStatus, protocol.ServicesOpLogs, protocol.ServicesOpStart, protocol.ServicesOpStop, protocol.ServicesOpRestart:
		if err := checkServiceName(req.Unit); err != nil {
			return resp, err
		}
		switch req.Op {
		case protocol.ServicesOpStatus:
			resp.Command = "systemctl status " + req.Unit
		case protocol.ServicesOpLogs:
			if req.Tail == 0 {
				req.Tail = servicesLogTailInit
			}
			if req.Tail < 1 || req.Tail > servicesLogTailMax {
				return resp, refuse("tail must be a number from 1 to %d", servicesLogTailMax)
			}
			resp.Command = fmt.Sprintf("journalctl -u %s.service -n %d --no-pager", req.Unit, req.Tail)
		default:
			resp.Command = "systemctl " + req.Op + " " + req.Unit + ".service"
			if !runningAsRoot() {
				resp.Command = "sudo " + resp.Command // what a non-root agent really runs (D-93)
			}
		}
	default:
		return resp, refuse("unknown operation")
	}
	if !systemdRunning() {
		return resp, refuse("this host does not run systemd")
	}

	var err error
	switch req.Op {
	case protocol.ServicesOpList:
		ctx, cancel := context.WithTimeout(ctx, servicesReadTimeout)
		defer cancel()
		resp.Services, err = listServices(ctx)
	case protocol.ServicesOpStatus:
		ctx, cancel := context.WithTimeout(ctx, servicesReadTimeout)
		defer cancel()
		resp.Status, err = serviceStatus(ctx, req.Unit)
	case protocol.ServicesOpLogs:
		ctx, cancel := context.WithTimeout(ctx, servicesReadTimeout)
		defer cancel()
		resp.Logs, resp.Truncated, err = serviceLogs(ctx, req.Unit, req.Tail)
	default:
		if err := checkMayChange(req.Unit); err != nil {
			return resp, err
		}
		ctx, cancel := context.WithTimeout(ctx, servicesChangeTimeout)
		defer cancel()
		err = changeService(ctx, req.Op, req.Unit)
	}
	return resp, err
}

// checkMayChange is the rule of D-82 and D-93: a root agent, or a service root allowed. It is checked here,
// on the host, whatever the server believes, because the agent trusts nobody. It also keeps
// the agent from stopping the very service that carries this session: that would cut the host
// off from the dashboard, and a restart would kill the call that asked for it half way.
func checkMayChange(unit string) error {
	// Root changes every service. An agent that is not root changes only the ones root allowed on
	// this host (M17, D-93), which passed a sudo probe when the agent started.
	if !runningAsRoot() && !serviceControlAllowed(unit) {
		if allowed := serviceControlHello(); len(allowed) > 0 {
			return refuse("this agent does not run as root, and %s is not one of the services root allowed on this host (%s). To allow it, run on the host: sudo headnode allow-service %s",
				unit, strings.Join(allowed, ", "), unit)
		}
		return refuse("this agent does not run as root, so it can only look at services. To let the dashboard change one, run on the host: sudo headnode allow-service %s", unit)
	}
	if unit == serviceName {
		return refuse("%s is the agent itself: change it from the host (sudo headnode update, or systemctl in the Shell tab)", unit)
	}
	return nil
}

// ------------------------------------------------------------ what systemd says

// listServices is the loaded units plus the unit files that are not loaded (an inactive service
// is not loaded at all, so `list-units` alone would hide most of the host's services), sorted
// by name. Template units are left out: nothing runs under that name.
func listServices(ctx context.Context) ([]protocol.Service, error) {
	out, errText, err := runCommand(ctx, "systemctl", "list-units", "--type=service", "--all", "--plain", "--no-legend", "--no-pager", "--full")
	if err != nil {
		return nil, systemctlError("list the units", errText, err)
	}
	services := parseUnitList(out)

	// The unit files say whether a service starts at boot, and name the ones that are not loaded.
	files, errText, err := runCommand(ctx, "systemctl", "list-unit-files", "--type=service", "--no-legend", "--no-pager", "--full")
	if err != nil {
		return nil, systemctlError("list the unit files", errText, err)
	}
	index := make(map[string]int, len(services)) // name -> its place in services
	for i := range services {
		index[services[i].Name] = i
	}
	for _, f := range parseUnitFiles(files) {
		if i, ok := index[f.name]; ok {
			services[i].Enabled = f.state
			continue
		}
		index[f.name] = len(services)
		services = append(services, protocol.Service{Name: f.name, Load: "not-loaded", Active: "inactive", Sub: "dead", Enabled: f.state})
	}
	sort.Slice(services, func(i, j int) bool { return services[i].Name < services[j].Name })
	return services, nil
}

// serviceFromUnit turns "caddy.service" into "caddy" and says whether this is a service that
// should be listed: it ends in .service, has a name this agent would accept, and is not a template.
func serviceFromUnit(unit string) (string, bool) {
	name, ok := strings.CutSuffix(unit, ".service")
	if !ok || checkServiceName(name) != nil {
		return "", false
	}
	return name, true
}

// parseUnitList reads `systemctl list-units --plain --no-legend`: UNIT LOAD ACTIVE SUB then the
// description. A unit that is not found or failed may start with a marker (a dot or a cross).
func parseUnitList(out string) []protocol.Service {
	var list []protocol.Service
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimLeft(line, " \t●○×*↻")
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		name, ok := serviceFromUnit(fields[0])
		if !ok {
			continue
		}
		list = append(list, protocol.Service{
			Name: name, Load: fields[1], Active: fields[2], Sub: fields[3],
			Description: strings.Join(fields[4:], " "),
		})
	}
	return list
}

// unitFileEntry is one line of `list-unit-files`. Not called unitFile: service.go has a function by that name.
type unitFileEntry struct{ name, state string }

// parseUnitFiles reads `systemctl list-unit-files --no-legend`: UNIT FILE, STATE and (on newer
// systemd) PRESET.
func parseUnitFiles(out string) []unitFileEntry {
	var list []unitFileEntry
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		if name, ok := serviceFromUnit(fields[0]); ok {
			list = append(list, unitFileEntry{name: name, state: fields[1]})
		}
	}
	return list
}

// serviceStatus is `systemctl show` of one unit. `show` is meant for programs: its output is
// KEY=value lines and does not change with the width of a terminal.
func serviceStatus(ctx context.Context, name string) (*protocol.ServiceStatus, error) {
	out, errText, err := runCommand(ctx, "systemctl", "show", name+".service", "--no-pager",
		"--property=Description,LoadState,ActiveState,SubState,UnitFileState,ActiveEnterTimestamp,MainPID,MemoryCurrent,FragmentPath")
	if err != nil {
		return nil, systemctlError("read the unit", errText, err)
	}
	p := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if key, value, ok := strings.Cut(line, "="); ok {
			p[key] = strings.TrimSpace(value)
		}
	}
	if p["LoadState"] == "not-found" {
		return nil, fmt.Errorf("there is no service named %s on this host", name)
	}
	status := &protocol.ServiceStatus{
		Service: protocol.Service{
			Name: name, Description: p["Description"], Load: p["LoadState"], Active: p["ActiveState"],
			Sub: p["SubState"], Enabled: p["UnitFileState"],
		},
		Since:    p["ActiveEnterTimestamp"],
		UnitFile: p["FragmentPath"],
	}
	status.MainPID, _ = strconv.Atoi(p["MainPID"])
	// "[not set]" when systemd does not account for the unit's memory, and 2^64-1 on some versions.
	if n, err := strconv.ParseUint(p["MemoryCurrent"], 10, 64); err == nil && n != ^uint64(0) {
		status.Memory = n
	}
	return status, nil
}

// serviceLogs is the last `tail` journal lines of one unit. An account that may not read the
// system journal gets an empty answer and a hint from journalctl, not an error: that case is
// told apart, because the person can fix it (D-82).
func serviceLogs(ctx context.Context, name string, tail int) (text string, truncated bool, err error) {
	out, errText, err := runCommand(ctx, "journalctl", "-u", name+".service", "-n", strconv.Itoa(tail), "--no-pager", "-o", "short-iso")
	if err != nil {
		if journalNotReadable(errText) {
			return "", false, journalHintError()
		}
		return "", false, systemctlError("read the journal", errText, err)
	}
	// journalctl prints its hint on stderr and "-- No entries --" on stdout: for an account that
	// is not in a journal group the second is not the truth, only all it can see.
	if t := strings.TrimSpace(out); (t == "" || strings.HasPrefix(t, "-- No entries --")) && journalNotReadable(errText) {
		return "", false, journalHintError()
	}
	if len(out) > servicesLogMaxBytes {
		out, truncated = out[len(out)-servicesLogMaxBytes:], true
		out = strings.ToValidUTF8(out, "�")
	}
	return out, truncated, nil
}

// journalNotReadable recognises what journalctl says when the account is not in `systemd-journal`
// or `adm`: it either refuses, or answers with nothing and a hint.
func journalNotReadable(stderr string) bool {
	return strings.Contains(stderr, "insufficient permissions") ||
		strings.Contains(stderr, "not seeing messages from other users and the system")
}

func journalHintError() error {
	account := agentUser()
	if account == "" {
		account = "<the agent's user>"
	}
	return fmt.Errorf("this agent's account (%s) may not read the system journal. On the host run: sudo usermod -aG systemd-journal %s, then restart the agent (sudo systemctl restart %s)",
		account, account, serviceName)
}

// changeService runs `systemctl start|stop|restart <unit>.service`. Anything systemctl says
// about a failure is passed on.
func changeService(ctx context.Context, op, name string) error {
	program, args := "systemctl", []string{op, name + ".service"}
	if !runningAsRoot() {
		// Not root: through the one sudo rule that names exactly this command (M17, D-93). The
		// arguments are separate, and the path is the one the rule was written with.
		sudo, ctl := serviceControlPrograms()
		if sudo == "" || ctl == "" {
			return refuse("sudo is not set up for this agent: run on the host: sudo headnode allow-service %s", name)
		}
		program, args = sudo, []string{"-n", "--", ctl, op, name + ".service"}
	}
	_, errText, err := runCommand(ctx, program, args...)
	if err != nil {
		return systemctlError(op+" "+name, errText, err)
	}
	return nil
}

// systemctlError turns a failed run into one message: what was tried, and what the program said.
func systemctlError(what, stderr string, err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("could not %s: systemd took too long", what)
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if stderr == "" {
			return fmt.Errorf("could not %s: it exited with status %d", what, exit.ExitCode())
		}
		return fmt.Errorf("could not %s: %s", what, stderr)
	}
	return fmt.Errorf("could not %s: %v", what, err) // the program could not run at all
}

// ------------------------------------------------------------ watched units

// The list the server asked this agent to watch (D-82). It lives in memory: the server sends it
// again after every connection, so nothing about it is kept on the host.
var watched struct {
	mu    sync.Mutex
	units []string
}

// setWatched replaces the list. Names that are not the name of a service are dropped, and so is
// everything past MaxWatched: the server checks them as well, and this agent trusts nobody.
func setWatched(units []string) {
	seen := map[string]bool{}
	var clean []string
	for _, u := range units {
		if checkServiceName(u) != nil || seen[u] || len(clean) >= protocol.MaxWatched {
			continue
		}
		seen[u] = true
		clean = append(clean, u)
	}
	watched.mu.Lock()
	watched.units = clean
	watched.mu.Unlock()
}

// watchedStates is what the heartbeat carries as `units`: for each watched unit, what
// `systemctl is-active` says. It is nil when nothing is watched and when the answer cannot be
// trusted (a program that did not run, a different number of lines): the server then keeps what
// it knew, rather than calling every unit down because one look failed.
func watchedStates(ctx context.Context) map[string]string {
	watched.mu.Lock()
	units := append([]string(nil), watched.units...)
	watched.mu.Unlock()
	if len(units) == 0 || !servicesSupported || !systemdRunning() {
		return nil
	}
	args := []string{"is-active", "--no-pager", "--"}
	for _, u := range units {
		args = append(args, u+".service")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// Exit status 3 only says that some unit is not active, which is the answer, not a failure.
	out, _, err := runCommand(ctx, "systemctl", args...)
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return nil
	}
	lines := strings.Fields(out)
	if len(lines) != len(units) {
		return nil
	}
	states := make(map[string]string, len(units))
	for i, u := range units {
		states[u] = lines[i]
	}
	return states
}
