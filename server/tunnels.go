package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/coder/websocket"

	"headnode/protocol"
)

// Tunnels between two hosts (M14, D-77). A tunnel is a row of the `tunnels` table, and the
// tunnelManager makes the running world match the table: it brings a tunnel up when it is
// enabled and both hosts are here, and takes it down when it is not. One goroutine decides
// (run), looking at every tunnel every few seconds and whenever something that could change
// the answer happens (kick), instead of one goroutine per tunnel that would each have to
// notice every one of those things on its own.

// tunnelAgentFrom is the first agent that serves `listen` and `rconn` (D-77). Like
// dockerRunAsFrom (D-75): a version, not a guess.
const tunnelAgentFrom = "0.14.0"

const (
	maxTunnelsPerSource = 20  // the agent's own limit of listeners, checked first here
	maxTunnelNote       = 100 // characters
)

// The states of a stored tunnel. What is happening to an enabled one right now (active,
// waiting, an error) is not stored: it is in the manager's memory.
const (
	tunnelEnabled       = "enabled"
	tunnelStoppedAtHost = "stopped_at_host" // the person at a host closed it (D-78); only Enable brings it back
	tunnelDisabled      = "disabled"        // the creator lost the right to it, or it expired; see the reason
)

// reasonExpired is the reason of a tunnel that was disabled by its expiry.
const reasonExpired = "expired"

// supportsTunnels says whether an agent's version is one that serves `listen` and `rconn`.
// A version that is not known counts as too old: it is never asked.
func supportsTunnels(version string) bool {
	_, ok := protocol.ParseVersion(version)
	return ok && !protocol.VersionOlder(version, tunnelAgentFrom)
}

// tunnelRow is a row of the tunnels table.
type tunnelRow struct {
	ID        int64
	CreatedBy int64
	SrcID     string
	SrcPort   int
	DstID     string
	DstPort   int
	State     string
	Reason    string
	Note      string
	ExpiresAt sql.NullInt64 // not Valid = never
	CreatedAt int64
}

const tunnelColumns = `id, created_by, src_agent_id, src_port, dst_agent_id, dst_port, state, reason, note, expires_at, created_at`

func scanTunnel(rows interface{ Scan(...any) error }) (tunnelRow, error) {
	var t tunnelRow
	err := rows.Scan(&t.ID, &t.CreatedBy, &t.SrcID, &t.SrcPort, &t.DstID, &t.DstPort, &t.State, &t.Reason, &t.Note, &t.ExpiresAt, &t.CreatedAt)
	return t, err
}

// loadTunnels reads tunnels; where is a fixed fragment written in this package, never input.
// It reads every row and closes the cursor before it returns: the database has one
// connection, so a caller that asked it something else while a cursor was open would wait
// for itself forever.
func (s *Server) loadTunnels(where string, args ...any) ([]tunnelRow, error) {
	rows, err := s.db.Query(`SELECT `+tunnelColumns+` FROM tunnels`+where+` ORDER BY id`, args...)
	if err != nil {
		return nil, fmt.Errorf("query tunnels: %w", err)
	}
	defer rows.Close()
	var out []tunnelRow
	for rows.Next() {
		t, err := scanTunnel(rows)
		if err != nil {
			return nil, fmt.Errorf("scan tunnel: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// loadTunnel reads one tunnel; ok is false when there is none.
func (s *Server) loadTunnel(id int64) (t tunnelRow, ok bool, err error) {
	t, err = scanTunnel(s.db.QueryRow(`SELECT `+tunnelColumns+` FROM tunnels WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return tunnelRow{}, false, nil
	}
	return t, err == nil, err
}

func (t tunnelRow) expired(now time.Time) bool {
	return t.ExpiresAt.Valid && now.Unix() >= t.ExpiresAt.Int64
}

// hostLabel is a host's name for a message or the audit log, or its id when it is gone.
func (s *Server) hostLabel(id string) string {
	var name string
	if err := s.db.QueryRow(`SELECT name FROM agents WHERE id = ?`, id).Scan(&name); err != nil {
		return id
	}
	return name
}

// label is how the audit log writes a tunnel: "web-01:15432 -> db-01:5432".
func (s *Server) tunnelLabel(t tunnelRow) string {
	return fmt.Sprintf("%s:%d -> %s:%d", s.hostLabel(t.SrcID), t.SrcPort, s.hostLabel(t.DstID), t.DstPort)
}

// tunnelVerdict says whether the tunnel may exist right now: "" when it may, otherwise the
// reason it may not, which is what the tunnel is disabled with. The creator needs the role
// of a shell on both hosts (D-77): the same right a person has to open a terminal there,
// asked again every time instead of only at creation, so a stored tunnel cannot outlive the
// right that made it. An error means the question could not be answered, which is not a
// "no": the caller leaves the tunnel as it is.
func (s *Server) tunnelVerdict(t tunnelRow) (string, error) {
	var admin, disabled int
	err := s.db.QueryRow(`SELECT is_admin, disabled FROM users WHERE id = ?`, t.CreatedBy).Scan(&admin, &disabled)
	if errors.Is(err, sql.ErrNoRows) {
		return "the user who made it was deleted", nil
	}
	if err != nil {
		return "", fmt.Errorf("look up the creator: %w", err)
	}
	if disabled == 1 {
		return "the user who made it is disabled", nil
	}
	creator := user{ID: t.CreatedBy, IsAdmin: admin == 1}
	for _, id := range []string{t.SrcID, t.DstID} {
		exists, err := s.hostExists(id)
		if err != nil {
			return "", err
		}
		if !exists {
			return "a host of this tunnel was deleted", nil
		}
		allowed, err := s.can(creator, id, actionShell)
		if err != nil {
			return "", err
		}
		if !allowed {
			return "the user who made it may no longer open a shell on " + s.hostLabel(id), nil
		}
	}
	return "", nil
}

// tunnelWaitingFor says what a tunnel that is not up is waiting for: "" when both hosts are
// here and can serve it, otherwise a short text for the page.
func (s *Server) tunnelWaitingFor(t tunnelRow) string {
	for _, id := range []string{t.SrcID, t.DstID} {
		if online, _ := s.agents.status(id); !online {
			return "waiting for " + s.hostLabel(id)
		}
		if !supportsTunnels(s.agents.agentVersion(id)) {
			return "update the agent on " + s.hostLabel(id) + " (" + tunnelAgentFrom + " or later)"
		}
	}
	return ""
}

// ------------------------------------------------------------------- the manager

// tunnelRun is one attempt to keep a tunnel up. Its fields are guarded by the manager's lock.
type tunnelRun struct {
	cancel  context.CancelFunc
	started time.Time
	conns   int // connections open now
	total   int // connections carried since it started
	ended   bool
	failure string    // why it ended, when the agent said (an error to show), else ""
	retryAt time.Time // not before: an agent that refused is not asked again at once
}

type tunnelManager struct {
	s *Server

	// Fields so that tests can use short ones.
	tick       time.Duration // how often it looks at every tunnel
	retryAfter time.Duration // how long it waits after an agent refused to listen
	// A tunnel that ended sooner than this never really came up (the agent refused at
	// once): it is shown as an error and not audited as a tunnel that went down, which would
	// otherwise write a line every time it is tried again.
	startGrace time.Duration

	kickCh chan struct{}

	mu   sync.Mutex
	ctx  context.Context // set by run: until then nothing is brought up
	runs map[int64]*tunnelRun
}

func newTunnelManager(s *Server) *tunnelManager {
	return &tunnelManager{
		s:          s,
		tick:       5 * time.Second,
		retryAfter: time.Minute,
		startGrace: 2 * time.Second,
		kickCh:     make(chan struct{}, 1),
		runs:       map[int64]*tunnelRun{},
	}
}

// RunTunnels keeps the stored tunnels up until ctx ends. The server starts it once.
func (s *Server) RunTunnels(ctx context.Context) {
	s.tunnels.run(ctx)
}

// kick asks for a look at every tunnel now instead of at the next tick. Whoever changes
// something that decides whether a tunnel may exist (a role, a user, a host, a tunnel)
// calls it. One waiting request is as good as many.
func (m *tunnelManager) kick() {
	select {
	case m.kickCh <- struct{}{}:
	default:
	}
}

func (m *tunnelManager) run(ctx context.Context) {
	m.mu.Lock()
	m.ctx = ctx
	m.mu.Unlock()

	ticker := time.NewTicker(m.tick)
	defer ticker.Stop()
	for {
		m.reconcile()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-m.kickCh:
		}
	}
}

// reconcile looks at every stored tunnel once.
func (m *tunnelManager) reconcile() {
	tunnels, err := m.s.loadTunnels("")
	if err != nil {
		slog.Error("load tunnels", "err", err)
		return
	}
	stored := make(map[int64]bool, len(tunnels))
	for _, t := range tunnels {
		stored[t.ID] = true
		m.reconcileOne(t)
	}
	// A tunnel that was deleted: its worker goes with it.
	m.mu.Lock()
	for id, run := range m.runs {
		if !stored[id] {
			run.cancel()
			delete(m.runs, id)
		}
	}
	m.mu.Unlock()
}

func (m *tunnelManager) reconcileOne(t tunnelRow) {
	if t.State != tunnelEnabled {
		m.stop(t.ID)
		return
	}
	if t.expired(time.Now()) {
		m.disable(t, reasonExpired)
		return
	}
	reason, err := m.s.tunnelVerdict(t)
	if err != nil {
		slog.Error("check a tunnel", "tunnel", t.ID, "err", err)
		return // cannot tell: leave it as it is
	}
	if reason != "" {
		m.disable(t, reason)
		return
	}

	m.mu.Lock()
	run := m.runs[t.ID]
	busy := run != nil && (!run.ended || time.Now().Before(run.retryAt))
	closed := m.ctx == nil || m.ctx.Err() != nil
	m.mu.Unlock()
	if busy || closed || m.s.tunnelWaitingFor(t) != "" {
		return
	}
	m.start(t)
}

// start brings a tunnel up. The caller has checked that it is not running.
func (m *tunnelManager) start(t tunnelRow) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if run := m.runs[t.ID]; run != nil && (!run.ended || time.Now().Before(run.retryAt)) {
		return // another look got here first
	}
	ctx, cancel := context.WithCancel(m.ctx)
	run := &tunnelRun{cancel: cancel, started: time.Now()}
	m.runs[t.ID] = run
	go m.work(ctx, t, run)
}

// stop takes a tunnel down, and forgets how it went: the next time it is enabled it starts
// clean, not with the old error.
func (m *tunnelManager) stop(id int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if run := m.runs[id]; run != nil {
		run.cancel()
		delete(m.runs, id)
	}
}

// disable sets an enabled tunnel to disabled with a reason, takes it down and audits it.
// The update only touches a tunnel that is still enabled, so a person who deleted or
// stopped it at the same moment is not overwritten.
func (m *tunnelManager) disable(t tunnelRow, reason string) {
	m.stop(t.ID)
	res, err := m.s.db.Exec(`UPDATE tunnels SET state = ?, reason = ? WHERE id = ? AND state = ?`, tunnelDisabled, reason, t.ID, tunnelEnabled)
	if err != nil {
		slog.Error("disable a tunnel", "tunnel", t.ID, "err", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 1 {
		m.s.audit(0, t.SrcID, "tunnel_disable", fmt.Sprintf("tunnel=%d %s reason=%s", t.ID, m.s.tunnelLabel(t), reason))
	}
}

// work is one attempt: it serves the tunnel until it ends, and records how it went.
func (m *tunnelManager) work(ctx context.Context, t tunnelRow, run *tunnelRun) {
	failure := m.serve(ctx, t, run)

	m.mu.Lock()
	run.ended = true
	run.failure = failure
	if failure != "" {
		run.retryAt = time.Now().Add(m.retryAfter)
	}
	up, total := time.Since(run.started), run.total
	m.mu.Unlock()

	if up >= m.startGrace {
		detail := fmt.Sprintf("tunnel=%d %s up=%s connections=%d", t.ID, m.s.tunnelLabel(t), up.Round(time.Second), total)
		if failure != "" {
			detail += " reason=" + clip(auditText(failure), maxAuditError)
		}
		m.s.audit(0, t.SrcID, "tunnel_down", detail) // nobody did it: a person stopping it has their own line
	}
}

// serve opens the `listen` session on the source host and, for every connection the agent
// reports, joins the source and the destination until the session ends. It returns what the
// agent said when it refused (a port in use, say), or "" when it ended for any other reason.
func (m *tunnelManager) serve(ctx context.Context, t tunnelRow, run *tunnelRun) string {
	// `To` is only for the list the person at the source host can read (D-78).
	to := net.JoinHostPort(m.s.hostLabel(t.DstID), strconv.Itoa(t.DstPort))
	listen, err := m.s.openInternal(ctx, t.CreatedBy, t.SrcID, protocol.KindListen, protocol.ListenParams{Port: t.SrcPort, To: to})
	if err != nil {
		if errors.Is(err, errAgentOffline) || ctx.Err() != nil {
			return "" // the host went away, or we were stopped: the manager waits for it
		}
		return err.Error()
	}
	defer listen.close()
	listen.conn.SetReadLimit(4096) // all it ever says is {"type":"incoming","conn":N}

	// Whatever ends this function ends everything started from it: the ping loop and the
	// connections. The deferred calls run last-in-first-out, so they are stopped and waited
	// for before the session is closed.
	ctx, stop := context.WithCancel(ctx)
	var bridges sync.WaitGroup
	defer func() {
		stop()
		bridges.Wait()
	}()
	go keepAlive(ctx, listen.conn)

	for {
		_, data, err := listen.conn.Read(ctx)
		if err != nil {
			return agentRefusal(err)
		}
		var in protocol.Incoming
		if json.Unmarshal(data, &in) != nil || in.Type != protocol.TypeIncoming {
			continue
		}
		bridges.Add(1)
		go func() {
			defer bridges.Done()
			m.bridge(ctx, t, run, listen.id, in.Conn)
		}()
	}
}

// agentRefusal is the reason an agent gave for closing a session with an error, or "" for
// every other way a session ends.
func agentRefusal(err error) string {
	var closed websocket.CloseError
	if errors.As(err, &closed) && closed.Code == websocket.StatusInternalError {
		return closed.Reason
	}
	return ""
}

// keepAlive pings a connection the server only reads from, like the relay does for the two
// it joins, so a host that vanished without saying goodbye is noticed.
func keepAlive(ctx context.Context, conn *websocket.Conn) {
	ticker := time.NewTicker(relayPingEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		pingCtx, cancel := context.WithTimeout(ctx, relayPingTimeout)
		err := conn.Ping(pingCtx)
		cancel()
		if err != nil {
			conn.CloseNow() // the read in serve fails, and the tunnel is tried again
			return
		}
	}
}

// bridge joins one accepted connection: an `rconn` session on the source, which takes it,
// and a `tunnel` session on the destination, which dials its own loopback. The relay copies
// between them without reading it, as for every other session.
func (m *tunnelManager) bridge(ctx context.Context, t tunnelRow, run *tunnelRun, listenerID string, conn int64) {
	// Checked for every connection (D-77), not only when the tunnel came up.
	if reason, err := m.s.tunnelVerdict(t); err != nil || reason != "" {
		m.kick() // so that it is disabled now, and not at the next tick
		return   // the agent closes the connection it holds after 15 seconds
	}

	var src, dst *internalSession
	var srcErr, dstErr error
	var opening sync.WaitGroup
	opening.Add(2)
	go func() {
		defer opening.Done()
		src, srcErr = m.s.openInternal(ctx, t.CreatedBy, t.SrcID, protocol.KindRConn, protocol.RConnParams{Listener: listenerID, Conn: conn})
	}()
	go func() {
		defer opening.Done()
		target := net.JoinHostPort("127.0.0.1", strconv.Itoa(t.DstPort))
		dst, dstErr = m.s.openInternal(ctx, t.CreatedBy, t.DstID, protocol.KindTunnel, protocol.TunnelParams{Target: target})
	}()
	opening.Wait()
	if srcErr != nil || dstErr != nil {
		if src != nil {
			src.close()
		}
		if dst != nil {
			dst.close()
		}
		if ctx.Err() == nil {
			slog.Warn("could not join a tunnel connection", "tunnel", t.ID, "source", srcErr, "destination", dstErr)
		}
		return
	}
	defer src.close()
	defer dst.close()

	m.countConnection(run, +1)
	defer m.countConnection(run, -1)
	relay(ctx, src.conn, dst.conn)
}

func (m *tunnelManager) countConnection(run *tunnelRun, delta int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	run.conns += delta
	if delta > 0 {
		run.total++
	}
}

// ------------------------------------------------------- sessions the server opens itself

// internalSession is a session that the server opened for itself and plays the client side
// of, like the `download` of openHostFile: no browser ever attaches to it.
type internalSession struct {
	id   string
	conn *websocket.Conn
	s    *Server
	sess *session
}

// close ends the session and the connection. Safe to call twice.
func (i *internalSession) close() {
	i.conn.CloseNow()
	i.s.sessions.end(i.sess)
}

// openInternal asks a host to open a session of this kind and waits for it to arrive. The
// session belongs to userID, so that what ends a person's sessions (a disabled account, a
// lost role, a deleted host) ends it too, and it needs the role of a shell for as long as
// it lives. It has no login of its own: it belongs to the tunnel, not to a browser tab.
func (s *Server) openInternal(ctx context.Context, userID int64, hostID, kind string, params any) (*internalSession, error) {
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("encode session parameters: %w", err)
	}
	sess, err := s.sessions.create(userID, hostID, kind, actionShell, "", "")
	if err != nil {
		return nil, err
	}
	if err := s.agents.send(hostID, protocol.TypeOpen, protocol.Open{SessionID: sess.id, Kind: kind, Params: raw}); err != nil {
		s.sessions.end(sess)
		return nil, err
	}
	sess.claimBrowser() // nothing attaches on that side

	var conn *websocket.Conn
	select {
	case conn = <-sess.agentConn:
	case <-sess.done: // the countdown ran out, or the session was ended from outside
		return nil, errors.New("the host did not answer in time")
	case <-ctx.Done():
		s.sessions.end(sess)
		return nil, ctx.Err()
	}
	if !sess.tryPair() {
		conn.CloseNow()
		s.sessions.end(sess)
		return nil, errors.New("the host did not answer in time")
	}
	// Ending the session from outside must cut the connection: nothing else watches it.
	go func() {
		<-sess.done
		conn.CloseNow()
	}()
	return &internalSession{id: sess.id, conn: conn, s: s, sess: sess}, nil
}

// -------------------------------------------------------------------- status

// tunnelStatus is what a tunnel is doing now. status is a word for the page's colours:
// active, waiting, error, stopped_at_host, disabled or expired; text is what to say.
func (m *tunnelManager) status(t tunnelRow) (status, text string, conns int, since *time.Time) {
	switch {
	case t.State == tunnelStoppedAtHost:
		return "stopped_at_host", t.Reason, 0, nil
	case t.State == tunnelDisabled && t.Reason == reasonExpired, t.State == tunnelEnabled && t.expired(time.Now()):
		return "expired", "expired", 0, nil
	case t.State == tunnelDisabled:
		return "disabled", "disabled: " + t.Reason, 0, nil
	}

	m.mu.Lock()
	run := m.runs[t.ID]
	var started time.Time
	var ended bool
	var failure string
	if run != nil {
		started, ended, failure, conns = run.started, run.ended, run.failure, run.conns
	}
	m.mu.Unlock()

	switch {
	case run != nil && !ended && time.Since(started) >= m.startGrace:
		return "active", "active", conns, &started
	case run != nil && !ended:
		return "waiting", "starting", 0, nil
	case run != nil && failure != "":
		return "error", "error: " + failure, 0, nil
	}
	if waiting := m.s.tunnelWaitingFor(t); waiting != "" {
		return "waiting", waiting, 0, nil
	}
	return "waiting", "starting", 0, nil
}
