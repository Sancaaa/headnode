package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"

	"headnode/protocol"
)

// Version is the agent's own version, sent in hello and shown on the host's
// page. 0.2.0 added file transfers (`fetch`), 0.3.0 the file change reports
// (`file_change`), 0.4.0 the file manager's copy, chmod and props, and 0.5.0 the
// editor's read and write and folder downloads (zip), and 0.6.0 the unpacking of
// a folder sent to the host (`fetch` with extract), and 0.7.0 the Windows agent
// (system info and the Windows service), and 0.8.0 the "vnc" flag in the
// heartbeat (D-50) and starting and stopping the VNC server (D-51), and 0.9.0
// the same for a Linux desktop (D-54), and 0.9.1 the tray icon's safer service
// permissions (D-58), and 0.9.2 the security fixes of D-62 to D-64 (its own
// credentials never sent, the tray status in the registry, VNC passwords), and 0.11.0
// the agent's own `update` command, `sudo headnode update` on Linux and the tray's Update
// headnode… on Windows (D-67), and 0.11.1 the tray's version line and its Update item
// that can be pressed only when an update exists (D-68), and 0.12.0 the `docker`
// session and the `docker` flag in the heartbeat (D-70): an older
// agent ignores the command, stays silent or answers "unknown operation", so the
// version is how a person can tell whether a host is up to date, and 0.13.0 "run as"
// an app account and the `helper` mode behind it (D-73): an older agent would ignore
// `run_as` and open the session as its own account, which is why the server only sends
// it to a host whose hello lists the account, and 0.13.1 the `add`, `remove` and `user`
// commands that choose those accounts on the host (D-74), which 0.13.0 does not have: it
// only took them from the install command. Every change to what the program can do needs
// a new number here, or the dashboard says "up to date" and `sudo headnode update`
// changes nothing (D-66, D-67). 0.13.2 runs a docker session as an app account too (D-75),
// which 0.13.1 ignores and would open as its own account. 0.13.3 tells a compose file that is
// there but not readable from one that is gone (`unreadable_files`). 0.13.4 lets a sudo
// account be added when the agent's own account may use sudo too (D-76), in `headnode add` and
// when the agent starts: without the new number the dashboard says "up to date" and a host
// keeps refusing it. 0.14.0 adds the `listen` and `rconn` sessions, the source end of a
// tunnel between two hosts, and the `listeners` of the heartbeat (D-77): an older agent
// answers "unsupported session kind", so the server only uses them with this version or later.
// The same 0.14.0 lets a person at the host close all tunnels (`tunnel_stop`, the tray's
// Close all tunnels, `sudo headnode tunnels stop`, D-78): it has not shipped yet, so it needs
// no number of its own. 0.15.0 adds the `services` session and `service_change` report, the
// `watch_set` command and the `units` of the heartbeat, and `services` in hello (D-82): an older
// agent answers "unsupported session kind" and ignores `watch_set`, so the server only uses
// them with this version or later. 0.16.0 lets a non-root agent start, stop and restart the
// services root named with `sudo headnode allow-service` (`-service-control`, `service_control`
// in hello, D-93): an older agent refuses every change when it is not root, and sends no list.
// 0.16.1 adds `internal`, `subnet` and `project` to each Docker network and `state` to each
// member (D-96): an older agent leaves them out and the page shows the network without them.
// 0.16.2 adds `network_mode` to each Docker container (D-98): an older agent leaves it out
// and the Exposure tab simply has no `host` finding.
const Version = "0.16.2"

const (
	heartbeatInterval = 20 * time.Second
	writeTimeout      = 20 * time.Second

	// How long one dial + handshake may take. Without our own limit, a server
	// whose packets are silently dropped (a firewall, a dead route) would hold
	// us in the operating system's connect timeout, about 30 s, and the retry
	// rhythm would be unpredictable. Must stay below the server's session pair
	// timeout (30 s) and above Go's default 10 s TLS handshake timeout for
	// laggy or NAT64 links.
	connectTimeout = 25 * time.Second

	// Cap reconnect backoff so a host recovers promptly once a flaky link clears.
	maxBackoff = 15 * time.Second

	// A connection that stayed up this long counts as healthy, so the next
	// retry starts again from 1 s. One that dies within seconds (the server
	// rejects us, for example) keeps the delay growing.
	stableAfter = 30 * time.Second
)

// wsHTTPClient is shared across control and session WebSocket dials so slow TLS
// handshakes on laggy or NAT64 links get the full connectTimeout instead of
// http.DefaultTransport's 10 s limit.
var wsHTTPClient = newWSHTTPClient()

func newWSHTTPClient() *http.Client {
	tr, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return &http.Client{}
	}
	cloned := tr.Clone()
	cloned.TLSHandshakeTimeout = connectTimeout
	return &http.Client{Transport: cloned}
}

// Run keeps the agent connected until ctx is cancelled: whenever the control
// connection ends for any reason, it waits a little and connects again
// (architecture.md §3.1). It only returns on ctx cancellation or an error
// that retrying cannot fix.
func Run(ctx context.Context, cfg Config) error {
	// Fail fast: if this host cannot be inspected at all (an unsupported OS),
	// retrying forever would only fill the log.
	if _, err := readHostInfo(); err != nil {
		return fmt.Errorf("read host info: %w", err)
	}
	// Before the first connection, so before any file session can start (D-62).
	secretFile = cfg.Path
	setupRunAs(cfg.RunAs)        // once: the unit's list, checked and probed, before the first hello (D-73)
	startLatestWatcher(ctx, cfg) // Windows: the newest version, for the tray icon's Update item (D-68)
	publishTunnels()             // an empty list: whatever an earlier run left behind is no longer true
	watchTunnelSignal(ctx)       // Linux: `sudo headnode tunnels stop` arrives as a signal (D-78)
	// Once, before the first hello: the services root allowed, probed (M17, D-93).
	setupServiceControl(cfg.ServiceControl)

	attempt := 0
	for {
		slog.Info("connecting", "server", cfg.Server)

		// upFor is how long we were actually connected. It stays 0 when we never
		// got connected: the time spent dialing must not count as "healthy",
		// or a dial that hangs for 30 s would reset the backoff.
		var upFor time.Duration
		conn, err := connect(ctx, cfg)
		if err == nil {
			slog.Info("connected", "agent_id", cfg.AgentID)
			connectedAt := time.Now()
			err = heartbeatLoop(ctx, cfg, conn)
			upFor = time.Since(connectedAt)
		}
		writeStatus(false) // for the Windows tray icon (D-57): no longer connected
		if ctx.Err() != nil {
			return ctx.Err() // we were asked to stop (Ctrl+C)
		}

		attempt = nextAttempt(attempt, upFor)
		delay := backoffDelay(attempt)
		attempt++
		slog.Warn("connection lost, will retry", "err", err, "retry_in", delay.Round(10*time.Millisecond))

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
}

// nextAttempt decides where the backoff sequence continues: a connection that
// stayed up for stableAfter or longer starts it over, anything shorter
// (including a failed dial, upFor = 0) keeps it growing.
func nextAttempt(attempt int, upFor time.Duration) int {
	if upFor >= stableAfter {
		return 0
	}
	return attempt
}

// backoffDelay is how long to wait before retry number attempt (0, 1, 2, ...):
// 1 s, 2 s, 4 s, 8 s, capped at maxBackoff (15 s), plus up to 50% random jitter.
// The jitter stops hundreds of agents from reconnecting at the same moment after
// a server restart.
func backoffDelay(attempt int) time.Duration {
	delay := maxBackoff
	if attempt < 4 { // 1<<4 s = 16 s, already above the cap
		delay = time.Second << attempt
	}
	// math/rand is fine here: jitter only has to spread agents out, nobody
	// gains anything by predicting it (unlike secrets, see server/enroll.go).
	return delay + time.Duration(rand.Int64N(int64(delay/2)))
}

// wsURL turns the server address from agent.json plus a path into a WebSocket
// URL. The WebSocket library wants ws:// or wss://. Trimming "http" turns
// http://x into ws://x and https://x into wss://x.
func wsURL(server, path string) string {
	return "ws" + strings.TrimPrefix(server, "http") + path
}

// authHeader is how the agent proves who it is on every request after enrolling
// (protocol.md §1): "Authorization: Bearer <agent_id>.<agent_secret>".
func authHeader(cfg Config) http.Header {
	return http.Header{"Authorization": {"Bearer " + cfg.AgentID + "." + cfg.AgentSecret}}
}

// dialAgentWS dials an agent WebSocket endpoint with connectTimeout covering
// TCP, TLS, and the WebSocket upgrade.
func dialAgentWS(ctx context.Context, cfg Config, path string) (*websocket.Conn, string, error) {
	url := wsURL(cfg.Server, path)
	dialCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	conn, _, err := websocket.Dial(dialCtx, url, &websocket.DialOptions{
		HTTPClient: wsHTTPClient,
		HTTPHeader: authHeader(cfg),
	})
	return conn, url, err
}

// connect dials the server and sends hello. On success the caller owns the
// open connection and must close it.
func connect(ctx context.Context, cfg Config) (*websocket.Conn, error) {
	hello, err := readHostInfo() // read again each time: the IP addresses may have changed
	if err != nil {
		return nil, fmt.Errorf("read host info: %w", err)
	}
	// Who the agent is, and which accounts it can act as: only the ones that passed
	// every check, so the server never offers one the agent would refuse (D-73).
	hello.User, hello.RunAs, hello.RunAsDocker = runAsHello()
	// Whether the Services tab can work here (D-82): Linux booted with systemd.
	hello.Services = servicesSupported && systemdRunning()
	// The services a non-root agent may change through sudo (D-93): only the ones that passed its probe.
	hello.ServiceControl = serviceControlHello()

	conn, url, err := dialAgentWS(ctx, cfg, "/agent/connect")
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", url, err)
	}

	if err := send(ctx, conn, protocol.TypeHello, hello); err != nil {
		conn.CloseNow()
		return nil, err
	}
	return conn, nil
}

// heartbeatLoop sends a heartbeat every 20 seconds and listens for the server's
// commands, until the connection ends. Then it closes the connection.
//
// ctx is the agent's own lifetime. Sessions use it rather than the
// connection's context: a shell has its own WebSocket, so it should not die
// just because the control connection dropped for a moment.
func heartbeatLoop(ctx context.Context, cfg Config, conn *websocket.Conn) error {
	defer conn.CloseNow()

	// A WebSocket connection must be read, or the library never sees the
	// server's close frame, and the server's commands arrive on it. The reader
	// runs on its own goroutine and cancels connCtx when the connection ends,
	// which is how this loop notices a dropped connection.
	connCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	readFailed := make(chan error, 1)
	// A command that changes something a heartbeat reports (the VNC server) nudges
	// this channel, and the loop below sends a heartbeat at once instead of in up
	// to 20 seconds. One slot is enough: a nudge that finds the slot full is
	// already as good as delivered.
	kick := make(chan struct{}, 1)
	nudge := func() {
		select {
		case kick <- struct{}{}:
		default:
		}
	}
	go func() {
		readFailed <- readCommands(connCtx, ctx, cfg, conn, nudge)
		cancel()
	}()

	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()

	// The zero value makes the first heartbeat report the CPU average since boot.
	var prevCPU cpuTimes
	var vnc vncProbe
	for {
		// A person at the host closed the tunnels (D-78): the server must hear it before it
		// looks at the listeners again, so it goes out ahead of the heartbeat. If the write
		// fails it stays pending and the next connection sends it.
		if err := sendPendingTunnelStop(connCtx, conn); err != nil {
			return err
		}
		hb, cur, err := readHeartbeat(prevCPU)
		if err != nil {
			return fmt.Errorf("read system info: %w", err)
		}
		prevCPU = cur
		hb.VNC = vnc.listening()
		hb.VNCControl = canControlVNC()
		if hb.VNC {
			hb.VNCPassword = vncPassword() // for the server alone, never shown in a host list (D-64)
		}
		hb.Docker = dockerStatusAt(dockerSocket) // a /_ping with a one-second limit, so the Docker tab only exists where it can work (D-70)
		hb.Listeners = collectListeners()        // the ports this host listens on, for the Network tab and the tunnel dialog (D-77)
		hb.Units = watchedStates(connCtx)        // the states of the units the server asked to watch (D-82)
		if err := send(connCtx, conn, protocol.TypeHeartbeat, hb); err != nil {
			return err
		}
		writeStatus(true) // for the Windows tray icon (D-57): a heartbeat just went out

		select {
		case <-connCtx.Done():
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("server closed the connection: %w", <-readFailed)
		case <-ticker.C:
		case <-kick:
			vnc.at = time.Time{} // look again now, the whole point is to see what just changed
		case <-tunnelStopWake:
			// Round again: the stop goes out at the top, and the heartbeat after it no longer
			// lists the listeners that were just closed.
		}
	}
}

// readCommands handles what the server sends on the control connection: `open`
// (start a session), `fetch` (download a file) and `vnc_set`. It returns when
// the connection ends. nudge asks the heartbeat loop for an immediate heartbeat.
func readCommands(connCtx, agentCtx context.Context, cfg Config, conn *websocket.Conn, nudge func()) error {
	for {
		_, data, err := conn.Read(connCtx)
		if err != nil {
			return err
		}
		var env protocol.Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			slog.Warn("bad message from the server", "err", err)
			continue
		}
		switch env.Type {
		case protocol.TypeOpen:
			var open protocol.Open
			if err := json.Unmarshal(env.Data, &open); err != nil {
				slog.Warn("bad open message", "err", err)
				continue
			}
			// Each session runs on its own goroutine with its own WebSocket,
			// so a slow or stuck shell never holds up the control connection.
			go runSession(agentCtx, cfg, conn, open)
		case protocol.TypeFetch:
			var fetch protocol.Fetch
			if err := json.Unmarshal(env.Data, &fetch); err != nil {
				slog.Warn("bad fetch message", "err", err)
				continue
			}
			// A transfer can take minutes, so it gets its own goroutine like a
			// session does. It reports on this connection when it is done.
			go runFetch(agentCtx, cfg, conn, fetch)
		case protocol.TypeVNCSet:
			var set protocol.VNCSet
			if err := json.Unmarshal(env.Data, &set); err != nil {
				slog.Warn("bad vnc_set message", "err", err)
				continue
			}
			// Stopping a service can take seconds: not on the reading goroutine.
			go runVNCSet(set, nudge)
		case protocol.TypeWatchSet:
			var watch protocol.WatchSet
			if err := json.Unmarshal(env.Data, &watch); err != nil {
				slog.Warn("bad watch_set message", "err", err)
				continue
			}
			setWatched(watch.Units)
			nudge() // the states of the new list go out now, not in up to 20 seconds
		default:
			slog.Warn("unknown message from the server", "type", env.Type)
		}
	}
}

// send encodes one message and writes it as a text frame, with a deadline so
// a stuck network cannot block the agent forever.
func send(ctx context.Context, conn *websocket.Conn, msgType string, data any) error {
	msg, err := protocol.NewMessage(msgType, data)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	if err := conn.Write(ctx, websocket.MessageText, msg); err != nil {
		return fmt.Errorf("send %s: %w", msgType, err)
	}
	return nil
}
