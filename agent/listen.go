package agent

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/coder/websocket"

	"headnode/protocol"
)

// The limits of one host (D-77). They are variables only so that a test can lower them.
var (
	maxListeners     = 20               // listen sessions at once
	maxListenerConns = 64               // connections of one listener that are waiting or carrying bytes
	incomingWait     = 30 * time.Second // how long an accepted connection waits for its rconn session (matches server sessionPairTimeout)
)

// tunnelListener is one listen session: a port on this host's loopback, and the connections
// it accepted whose rconn session has not taken them yet.
type tunnelListener struct {
	port    int
	to      string                 // where the tunnel goes, for the person at this host (protocol.ListenParams.To)
	ln      net.Listener           // nil until the port is bound
	open    int                    // accepted and not finished: waiting, or carrying bytes
	next    int64                  // the number of the last accepted connection
	pending map[int64]*pendingConn // accepted, still waiting for their rconn session
	active  map[net.Conn]bool      // taken by an rconn session and carrying bytes
}

type pendingConn struct {
	conn  net.Conn
	timer *time.Timer // closes the connection when nobody came for it
}

// listenState is every listener of this agent. runListen and runRConn are different sessions
// (different goroutines, different WebSockets) that meet here: the id of the listen session
// is how an rconn session finds the connection it was asked to carry. One lock covers it all,
// because every operation is a few lines and nothing slow happens while it is held.
var listenState = struct {
	sync.Mutex
	byID map[string]*tunnelListener
}{byID: map[string]*tunnelListener{}}

// runListen serves a `listen` session (protocol.md §4): it listens on 127.0.0.1:port and says
// {"type":"incoming","conn":N} for every connection it accepts, until the server closes the
// session. The bytes of a connection do not travel here: the server opens an rconn session
// for it.
//
// The address is never anything but loopback (D-35): a tunnel between hosts must not turn a
// host into a listener for its whole network.
func runListen(ctx context.Context, conn *websocket.Conn, sessionID string, rawParams json.RawMessage) error {
	var params protocol.ListenParams
	if err := json.Unmarshal(rawParams, &params); err != nil {
		conn.Close(websocket.StatusInternalError, "bad session parameters")
		return err
	}
	if params.Port < 1 || params.Port > 65535 {
		err := errors.New("port must be a number from 1 to 65535")
		conn.Close(websocket.StatusInternalError, closeReason(err.Error()))
		return err
	}

	// The person at this host closed the tunnels (D-78) and the server does not know yet: a
	// listener it opens in that moment would undo it.
	if tunnelStopPending() {
		err := errors.New("the tunnels of this host were stopped here")
		conn.Close(websocket.StatusInternalError, closeReason(err.Error()))
		return err
	}

	l := &tunnelListener{port: params.Port, to: params.To, pending: map[int64]*pendingConn{}, active: map[net.Conn]bool{}}
	if !addListener(sessionID, l) {
		err := errors.New("this host already has " + strconv.Itoa(maxListeners) + " tunnel listeners")
		conn.Close(websocket.StatusInternalError, closeReason(err.Error()))
		return err
	}
	defer func() {
		removeListener(sessionID)
		publishTunnels() // after it is gone, so the list the person reads is the true one
	}()

	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(params.Port)))
	if err != nil {
		// "bind: address already in use", or "bind: permission denied" below 1024 for an
		// agent that is not root (D-48): what the person needs to hear.
		conn.Close(websocket.StatusInternalError, closeReason(describe(err)))
		return err
	}
	defer ln.Close()
	setListener(l, ln)
	publishTunnels()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// The server sends nothing on this session. Reading is how the agent notices that the
	// server closed it (the tunnel was deleted, or the server went away): the listener then
	// has no reason to exist, and closing it ends the Accept below.
	go func() {
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				ln.Close()
				return
			}
		}
	}()

	slog.Info("tunnel listener opened", "port", params.Port)
	defer slog.Info("tunnel listener closed", "port", params.Port)
	for {
		c, err := ln.Accept()
		if err != nil {
			return nil
		}
		n, ok := l.admit(c)
		if !ok {
			c.Close() // too many at once: the client sees the connection close, like a full server
			continue
		}
		if err := sendIncoming(ctx, conn, n); err != nil {
			l.discard(n)
			return err
		}
	}
}

// sendIncoming tells the server that connection n was accepted. The frame is bare, not an
// Envelope: it is a message of this session, not of the control connection.
func sendIncoming(ctx context.Context, conn *websocket.Conn, n int64) error {
	msg, err := json.Marshal(protocol.Incoming{Type: protocol.TypeIncoming, Conn: n})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return conn.Write(ctx, websocket.MessageText, msg)
}

// runRConn serves an `rconn` session (protocol.md §4): it takes the connection that a listen
// session of this agent accepted and copies bytes both ways, exactly like a tunnel session.
func runRConn(ctx context.Context, conn *websocket.Conn, rawParams json.RawMessage) error {
	var params protocol.RConnParams
	if err := json.Unmarshal(rawParams, &params); err != nil {
		conn.Close(websocket.StatusInternalError, "bad session parameters")
		return err
	}
	tcp, l, ok := takeConn(params.Listener, params.Conn)
	if !ok {
		// The listener closed, or nobody came in time and the connection was closed.
		err := errors.New("that connection is unknown or already gone")
		conn.Close(websocket.StatusInternalError, closeReason(err.Error()))
		return err
	}
	defer l.finish(tcp)
	defer tcp.Close()

	// One line per connection in the agent's own log: the server's audit log does not have
	// one (D-79), so this is where a connection can be found afterwards.
	slog.Info("tunnel connection opened", "port", l.port, "from", tcp.RemoteAddr())
	pipe(ctx, conn, tcp)
	slog.Info("tunnel connection closed", "port", l.port)
	return nil
}

// tunnelPorts are the ports this agent listens on for tunnels, so that the heartbeat can mark
// them (protocol.Listener.Tunnel).
func tunnelPorts() map[int]bool {
	listenState.Lock()
	defer listenState.Unlock()
	ports := make(map[int]bool, len(listenState.byID))
	for _, l := range listenState.byID {
		ports[l.port] = true
	}
	return ports
}

// addListener registers a listen session, unless the host is at its limit.
func addListener(id string, l *tunnelListener) bool {
	listenState.Lock()
	defer listenState.Unlock()
	if len(listenState.byID) >= maxListeners {
		return false
	}
	listenState.byID[id] = l
	return true
}

// removeListener forgets a listen session and closes the connections that still wait for
// their rconn session. A connection that is already carrying bytes belongs to its own
// session, which the server ends.
func removeListener(id string) {
	listenState.Lock()
	defer listenState.Unlock()
	l := listenState.byID[id]
	delete(listenState.byID, id)
	if l == nil {
		return
	}
	for n, p := range l.pending {
		p.timer.Stop()
		p.conn.Close()
		delete(l.pending, n)
	}
}

// admit numbers an accepted connection and makes it wait for its rconn session, for at most
// incomingWait. It refuses when the listener is at its limit.
func (l *tunnelListener) admit(c net.Conn) (int64, bool) {
	listenState.Lock()
	defer listenState.Unlock()
	if l.open >= maxListenerConns {
		return 0, false
	}
	l.next++
	n := l.next
	l.open++
	l.pending[n] = &pendingConn{conn: c, timer: time.AfterFunc(incomingWait, func() { l.discard(n) })}
	return n, true
}

// discard closes a connection that is still waiting: nobody came for it in time, or the
// server could not be told about it.
func (l *tunnelListener) discard(n int64) {
	listenState.Lock()
	defer listenState.Unlock()
	if p, ok := l.pending[n]; ok {
		p.timer.Stop()
		delete(l.pending, n)
		l.open--
		p.conn.Close()
	}
}

// finish says that a connection that was taken has ended, so that its place is free again.
func (l *tunnelListener) finish(c net.Conn) {
	listenState.Lock()
	defer listenState.Unlock()
	l.open--
	delete(l.active, c)
}

// setListener records the bound port, so that closeTunnelListeners can close it and the list of
// tunnels shows only those that are really listening.
func setListener(l *tunnelListener, ln net.Listener) {
	listenState.Lock()
	defer listenState.Unlock()
	l.ln = ln
}

// closeTunnelListeners closes every listener of this agent and every connection of theirs, the
// waiting ones and those that carry bytes, and says how many listeners there were. It is what
// "Close all tunnels" does here (D-78). The listen sessions then end by themselves, because
// their Accept fails.
func closeTunnelListeners() int {
	listenState.Lock()
	defer listenState.Unlock()
	for _, l := range listenState.byID {
		if l.ln != nil {
			l.ln.Close()
		}
		for n, p := range l.pending {
			p.timer.Stop()
			p.conn.Close()
			delete(l.pending, n)
			l.open--
		}
		for c := range l.active {
			c.Close() // its rconn session ends when the copy fails, and finish frees the place
		}
	}
	return len(listenState.byID)
}

// tunnelLines is what the person at this host can read about the tunnels that start here, one
// per listener that is really listening, sorted by port: `127.0.0.1:15432 → db-01:5432`. The
// agent cannot tell which of its ordinary `tunnel` sessions belong to a tunnel that ends here
// (a person's `hnctl forward` looks the same), so those are not in the list.
func tunnelLines() []string {
	listenState.Lock()
	var ports []int
	to := map[int]string{}
	for _, l := range listenState.byID {
		if l.ln != nil {
			ports = append(ports, l.port)
			to[l.port] = l.to
		}
	}
	listenState.Unlock()
	sort.Ints(ports)
	lines := make([]string, 0, len(ports))
	for _, port := range ports {
		line := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
		if to[port] != "" {
			line += " → " + to[port]
		}
		lines = append(lines, line)
	}
	return lines
}

// takeConn hands a waiting connection to the rconn session that asked for it. It works
// once: a second request for the same number finds nothing.
func takeConn(listenerID string, n int64) (net.Conn, *tunnelListener, bool) {
	listenState.Lock()
	defer listenState.Unlock()
	l := listenState.byID[listenerID]
	if l == nil {
		return nil, nil, false
	}
	p, ok := l.pending[n]
	if !ok {
		return nil, nil, false
	}
	p.timer.Stop()
	delete(l.pending, n)
	if l.active == nil {
		l.active = map[net.Conn]bool{}
	}
	l.active[p.conn] = true
	return p.conn, l, true
}
