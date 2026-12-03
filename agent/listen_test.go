package agent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"headnode/protocol"
)

// serveOnWebSocket runs serve on the agent's side of a WebSocket and returns the other side,
// which is where the server would be.
func serveOnWebSocket(t *testing.T, serve func(ctx context.Context, conn *websocket.Conn)) (*websocket.Conn, context.Context) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		serve(r.Context(), conn)
	}))
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	return conn, ctx
}

func startListen(t *testing.T, sessionID string, port int) (*websocket.Conn, context.Context) {
	t.Helper()
	params, _ := json.Marshal(protocol.ListenParams{Port: port})
	return serveOnWebSocket(t, func(ctx context.Context, conn *websocket.Conn) {
		runListen(ctx, conn, sessionID, params)
	})
}

func startRConn(t *testing.T, listener string, conn int64) (*websocket.Conn, context.Context) {
	t.Helper()
	params, _ := json.Marshal(protocol.RConnParams{Listener: listener, Conn: conn})
	return serveOnWebSocket(t, func(ctx context.Context, ws *websocket.Conn) {
		runRConn(ctx, ws, params)
	})
}

// freePort is a loopback port that nobody listens on right now.
func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// dialPort connects to a port of the agent under test, trying again for a moment: the
// listener starts on another goroutine, so it may not be there yet.
func dialPort(t *testing.T, port int) net.Conn {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		c, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err == nil {
			t.Cleanup(func() { c.Close() })
			return c
		}
		if time.Now().After(deadline) {
			t.Fatalf("nobody listens on port %d: %v", port, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func readIncoming(t *testing.T, ctx context.Context, server *websocket.Conn) protocol.Incoming {
	t.Helper()
	_, data, err := server.Read(ctx)
	if err != nil {
		t.Fatalf("waiting for an incoming message: %v", err)
	}
	var in protocol.Incoming
	if err := json.Unmarshal(data, &in); err != nil || in.Type != protocol.TypeIncoming {
		t.Fatalf("got %s, want an incoming message (err %v)", data, err)
	}
	return in
}

// wantClosedWithReason checks that the session ended with the agent's error code and a reason.
func wantClosedWithReason(t *testing.T, ctx context.Context, conn *websocket.Conn, what string) string {
	t.Helper()
	_, _, err := conn.Read(ctx)
	var closed websocket.CloseError
	if !errors.As(err, &closed) || closed.Code != websocket.StatusInternalError || closed.Reason == "" {
		t.Fatalf("%s: got %v, want a close with code 1011 and a reason", what, err)
	}
	return closed.Reason
}

// listenerCount is how many listen sessions the agent has now.
func listenerCount() int {
	listenState.Lock()
	defer listenState.Unlock()
	return len(listenState.byID)
}

// waitForNoListeners lets the listeners of the tests before this one finish ending: their
// sessions close on other goroutines.
func waitForNoListeners(t *testing.T) {
	t.Helper()
	waitForCondition(t, "the earlier listeners to end", func() bool { return listenerCount() == 0 })
}

func waitForCondition(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestListenAnnouncesAConnectionAndRConnCarriesIt(t *testing.T) {
	waitForNoListeners(t)
	port := freePort(t)
	server, ctx := startListen(t, "s_carry", port)

	client := dialPort(t, port)
	in := readIncoming(t, ctx, server)
	if in.Conn != 1 {
		t.Errorf("the first connection is number %d, want 1", in.Conn)
	}
	if !tunnelPorts()[port] {
		t.Errorf("tunnelPorts() = %v, want it to hold %d while the listener lives", tunnelPorts(), port)
	}

	rconn, rctx := startRConn(t, "s_carry", in.Conn)
	session := websocket.NetConn(rctx, rconn, websocket.MessageBinary)

	// Both ways, so that neither direction of the copy is untested.
	client.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := client.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 5)
	if _, err := io.ReadFull(session, got); err != nil || string(got) != "hello" {
		t.Fatalf("the session read %q (%v), want hello", got, err)
	}
	if _, err := session.Write([]byte("world")); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(client, got); err != nil || string(got) != "world" {
		t.Fatalf("the client read %q (%v), want world", got, err)
	}

	// The program on the source host hangs up: the session ends, with nothing to say.
	client.Close()
	if rest, err := io.ReadAll(session); err != nil || len(rest) != 0 {
		t.Errorf("after the client left: read %q, %v, want a clean end", rest, err)
	}
}

// Each connection has its own number, and a number can be taken once.
func TestRConnTakesAConnectionOnce(t *testing.T) {
	waitForNoListeners(t)
	port := freePort(t)
	server, ctx := startListen(t, "s_once", port)

	firstClient := dialPort(t, port)
	first := readIncoming(t, ctx, server)
	dialPort(t, port)
	second := readIncoming(t, ctx, server)
	if second.Conn == first.Conn {
		t.Fatalf("two connections have the number %d", first.Conn)
	}

	rconn, rctx := startRConn(t, "s_once", first.Conn)
	session := websocket.NetConn(rctx, rconn, websocket.MessageBinary)
	// A byte that gets through proves that this rconn has taken its connection, which is
	// what a second rconn for the same number must then not be able to do.
	firstClient.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := firstClient.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(session, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	again, actx := startRConn(t, "s_once", first.Conn)
	wantClosedWithReason(t, actx, again, "the same connection taken twice")
}

func TestRConnForAnUnknownConnection(t *testing.T) {
	waitForNoListeners(t)
	conn, ctx := startRConn(t, "s_nobody", 1)
	wantClosedWithReason(t, ctx, conn, "an rconn for a listener that does not exist")

	port := freePort(t)
	server, sctx := startListen(t, "s_known", port)
	dialPort(t, port)
	readIncoming(t, sctx, server)
	conn, ctx = startRConn(t, "s_known", 99)
	wantClosedWithReason(t, ctx, conn, "an rconn for a number that was never accepted")
}

func TestListenSaysWhyItCannot(t *testing.T) {
	waitForNoListeners(t)
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	conn, ctx := startListen(t, "s_busy", busy.Addr().(*net.TCPAddr).Port)
	wantClosedWithReason(t, ctx, conn, "a port that is in use")

	for _, port := range []int{0, 65536, -1} {
		conn, ctx := startListen(t, "s_bad", port)
		wantClosedWithReason(t, ctx, conn, "port "+strconv.Itoa(port))
	}
	waitForNoListeners(t) // a listener that failed gives its place back
}

func TestListenLimitsConnections(t *testing.T) {
	waitForNoListeners(t)
	oldMax := maxListenerConns
	maxListenerConns = 1
	t.Cleanup(func() { maxListenerConns = oldMax })
	port := freePort(t)
	server, ctx := startListen(t, "s_conns", port)

	dialPort(t, port)
	readIncoming(t, ctx, server) // takes the one place, and waits for its rconn

	// The second is accepted and closed at once, with no incoming message.
	second := dialPort(t, port)
	second.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, err := second.Read(make([]byte, 1))
	if err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("the connection over the limit: read gave %v, want it closed", err)
	}
}

func TestListenLimitsListeners(t *testing.T) {
	waitForNoListeners(t)
	oldMax := maxListeners
	maxListeners = 1
	t.Cleanup(func() { maxListeners = oldMax })
	port := freePort(t)
	startListen(t, "s_first", port)
	dialPort(t, port) // it is up, so it holds the only place

	conn, ctx := startListen(t, "s_second", freePort(t))
	wantClosedWithReason(t, ctx, conn, "a listener over the limit")
}

// Nobody came for the connection in time (the other host was slow, or the server lost the
// message): it is closed, and the number is gone.
func TestWaitingConnectionExpires(t *testing.T) {
	waitForNoListeners(t)
	oldWait := incomingWait
	incomingWait = 50 * time.Millisecond
	t.Cleanup(func() { incomingWait = oldWait })
	port := freePort(t)
	server, ctx := startListen(t, "s_expire", port)

	client := dialPort(t, port)
	in := readIncoming(t, ctx, server)

	client.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := client.Read(make([]byte, 1)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("the waiting connection: read gave %v, want it closed", err)
	}
	conn, rctx := startRConn(t, "s_expire", in.Conn)
	wantClosedWithReason(t, rctx, conn, "an rconn that came too late")
}

// The server closes the listen session when the tunnel is deleted: the port is free again.
func TestListenEndsWhenTheServerHangsUp(t *testing.T) {
	waitForNoListeners(t)
	port := freePort(t)
	server, _ := startListen(t, "s_end", port)
	dialPort(t, port)

	server.CloseNow()
	waitForCondition(t, "the listener to end", func() bool { return listenerCount() == 0 })
	if tunnelPorts()[port] {
		t.Errorf("tunnelPorts() still holds %d", port)
	}
	waitForCondition(t, "the port to be free", func() bool {
		ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err != nil {
			return false
		}
		ln.Close()
		return true
	})
}
