package agent

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/coder/websocket"

	"headnode/protocol"
)

// resetTunnelStop clears what a test that asks for a stop leaves behind: the stop that was
// never sent and the wake-up nobody took. Without it the next test would find its listener
// refused.
func resetTunnelStop(t *testing.T) {
	t.Helper()
	reset := func() {
		tunnelStop.Lock()
		tunnelStop.pending = false
		tunnelStop.Unlock()
		select {
		case <-tunnelStopWake:
		default:
		}
	}
	reset()
	t.Cleanup(reset)
}

// "Close all tunnels" closes the port, the connection that waits for its rconn session and
// the one that carries bytes, and records that the server must be told.
func TestCloseTunnelsAtHost(t *testing.T) {
	waitForNoListeners(t)
	resetTunnelStop(t)
	port := freePort(t)
	server, ctx := startListen(t, "s_stop", port)

	carried := dialPort(t, port)
	first := readIncoming(t, ctx, server)
	rconn, rctx := startRConn(t, "s_stop", first.Conn)
	session := websocket.NetConn(rctx, rconn, websocket.MessageBinary)
	carried.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := carried.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Read(make([]byte, 1)); err != nil { // it is taken, and carrying bytes
		t.Fatal(err)
	}
	waiting := dialPort(t, port)
	readIncoming(t, ctx, server) // accepted, and nobody has come for it

	closeTunnelsAtHost()

	for name, c := range map[string]net.Conn{"carrying bytes": carried, "waiting": waiting} {
		c.SetReadDeadline(time.Now().Add(5 * time.Second))
		if _, err := c.Read(make([]byte, 1)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("the connection that was %s: read gave %v, want it closed", name, err)
		}
	}
	waitForCondition(t, "the listener to end", func() bool { return listenerCount() == 0 })
	waitForCondition(t, "the port to be free", func() bool {
		ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err != nil {
			return false
		}
		ln.Close()
		return true
	})
	if !tunnelStopPending() {
		t.Error("the stop is not pending: the server would never be told")
	}
	select {
	case <-tunnelStopWake:
	default:
		t.Error("the control connection was not woken")
	}
}

// Between the person's click and the server's answer, the server may open a listener again:
// that would undo the click.
func TestListenIsRefusedWhileAStopIsPending(t *testing.T) {
	waitForNoListeners(t)
	resetTunnelStop(t)
	closeTunnelsAtHost()

	conn, ctx := startListen(t, "s_refused", freePort(t))
	reason := wantClosedWithReason(t, ctx, conn, "a listener while the stop is pending")
	if reason == "" {
		t.Error("the refusal has no reason")
	}
	if listenerCount() != 0 {
		t.Errorf("%d listeners, want none", listenerCount())
	}
}

func TestSendPendingTunnelStop(t *testing.T) {
	resetTunnelStop(t)

	// Nothing was asked: nothing is said.
	quiet, qctx := serveOnWebSocket(t, func(ctx context.Context, conn *websocket.Conn) {
		if err := sendPendingTunnelStop(ctx, conn); err != nil {
			t.Errorf("with nothing pending: %v", err)
		}
		conn.Close(websocket.StatusNormalClosure, "")
	})
	if _, data, err := quiet.Read(qctx); err == nil {
		t.Errorf("with nothing pending the agent sent %s", data)
	}

	// Asked: it is said once, and then it is not pending any more.
	tunnelStop.Lock()
	tunnelStop.pending = true
	tunnelStop.Unlock()
	loud, lctx := serveOnWebSocket(t, func(ctx context.Context, conn *websocket.Conn) {
		if err := sendPendingTunnelStop(ctx, conn); err != nil {
			t.Errorf("sending the stop: %v", err)
		}
		conn.Close(websocket.StatusNormalClosure, "")
	})
	_, data, err := loud.Read(lctx)
	if err != nil {
		t.Fatalf("waiting for tunnel_stop: %v", err)
	}
	var env protocol.Envelope
	if err := json.Unmarshal(data, &env); err != nil || env.Type != protocol.TypeTunnelStop {
		t.Fatalf("got %s, want a tunnel_stop message (err %v)", data, err)
	}
	waitForCondition(t, "the stop to stop being pending", func() bool { return !tunnelStopPending() })
}

// A write that fails (the connection dropped) must leave the stop pending, so that the next
// connection says it: otherwise the server brings the tunnels back.
func TestFailedTunnelStopStaysPending(t *testing.T) {
	resetTunnelStop(t)
	tunnelStop.Lock()
	tunnelStop.pending = true
	tunnelStop.Unlock()

	conn, ctx := serveOnWebSocket(t, func(ctx context.Context, conn *websocket.Conn) {})
	conn.CloseNow()
	time.Sleep(50 * time.Millisecond)
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if err := sendPendingTunnelStop(ctx, conn); err == nil {
		t.Fatal("sending on a closed connection worked")
	}
	if !tunnelStopPending() {
		t.Error("a stop that could not be sent is forgotten")
	}
}

func TestTunnelLines(t *testing.T) {
	waitForNoListeners(t)
	listenState.Lock()
	listenState.byID = map[string]*tunnelListener{}
	listenState.Unlock()
	t.Cleanup(func() {
		listenState.Lock()
		listenState.byID = map[string]*tunnelListener{}
		listenState.Unlock()
	})

	if lines := tunnelLines(); len(lines) != 0 {
		t.Fatalf("no listeners, got %v", lines)
	}

	// Made by hand, so that the order they were made in is not the order of the ports. "b" has
	// no destination (a server that does not send one), and "d" is never bound: it is not
	// listening yet, so it is not listed.
	for id, l := range map[string]*tunnelListener{
		"a": {port: 9000, to: "db-01:5432"},
		"b": {port: 80},
		"c": {port: 8080, to: "web-02:80"},
		"d": {port: 7000, to: "never-bound:1"},
	} {
		listenState.Lock()
		listenState.byID[id] = l
		listenState.Unlock()
		if id != "d" {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { ln.Close() })
			setListener(l, ln)
		}
	}

	want := []string{"127.0.0.1:80", "127.0.0.1:8080 → web-02:80", "127.0.0.1:9000 → db-01:5432"}
	got := tunnelLines()
	if len(got) != len(want) {
		t.Fatalf("tunnelLines() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestTrayTunnelRows(t *testing.T) {
	if rows := trayTunnelRows(nil, 3); len(rows) != 0 {
		t.Errorf("no tunnels: %v", rows)
	}
	three := []string{"a", "b", "c"}
	if rows := trayTunnelRows(three, 3); len(rows) != 3 || rows[2] != "c" {
		t.Errorf("as many as there are slots: %v", rows)
	}
	// One slot is spent on saying how many were left out, and the count includes the ones
	// that would have been in that slot.
	rows := trayTunnelRows([]string{"a", "b", "c", "d", "e"}, 3)
	if len(rows) != 3 || rows[0] != "a" || rows[1] != "b" || rows[2] != "…and 3 more" {
		t.Errorf("more than the slots: %v", rows)
	}
}
