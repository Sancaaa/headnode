package agent

import (
	"context"
	"log/slog"
	"sync"

	"github.com/coder/websocket"

	"headnode/protocol"
)

// "Close all tunnels" at the host (M14, D-78). The person at the machine can always stop the
// tunnels of this host without the dashboard: the tray icon on Windows (service control code
// 131), `sudo headnode tunnels stop` on Linux (SIGUSR1). Both end in closeTunnelsAtHost.
//
// Closing is not enough: the server stores its tunnels and would open the listeners again at
// its next look. So the agent also says `tunnel_stop` on the control connection, and the server
// then keeps every tunnel of this host down until someone enables it in the dashboard.

// tunnelStop remembers a stop that the server has not been told about yet. The control
// connection may be down when the person asks (the server is away, the network is out), and
// the stop must still reach it when it comes back: otherwise the server would open the
// listeners again as soon as the agent reconnects. It is kept in memory only; an agent that is
// restarted before it could say so forgets it, and the server then brings the tunnels back,
// which is how a restart of the whole machine behaves too.
var tunnelStop = struct {
	sync.Mutex
	pending bool
}{}

// tunnelStopWake wakes the control connection's loop, so the message goes out now and not at
// the next heartbeat. One waiting wake-up is as good as many.
var tunnelStopWake = make(chan struct{}, 1)

func tunnelStopPending() bool {
	tunnelStop.Lock()
	defer tunnelStop.Unlock()
	return tunnelStop.pending
}

// closeTunnelsAtHost is what a person at the host asked for: close every tunnel that starts
// here now, and have the server keep all of them (also those that end here) down. The ones
// that end here are ordinary `tunnel` sessions the server opened; it ends them when it learns
// of the stop.
func closeTunnelsAtHost() {
	// The stop is recorded and sent first, then the listeners close: a listener that ends
	// before the server knows why would look like a tunnel that went down and be tried again.
	tunnelStop.Lock()
	tunnelStop.pending = true
	tunnelStop.Unlock()
	select {
	case tunnelStopWake <- struct{}{}:
	default:
	}

	n := closeTunnelListeners()
	slog.Info("tunnels closed at the host's request", "listeners", n)
}

// sendPendingTunnelStop says `tunnel_stop` if the person asked for one and the server has not
// heard it yet. A failed write leaves it pending: the next connection sends it.
func sendPendingTunnelStop(ctx context.Context, conn *websocket.Conn) error {
	if !tunnelStopPending() {
		return nil
	}
	if err := send(ctx, conn, protocol.TypeTunnelStop, nil); err != nil {
		return err
	}
	tunnelStop.Lock()
	tunnelStop.pending = false
	tunnelStop.Unlock()
	return nil
}

// publishMu keeps two listeners that change at the same moment from writing the list in the
// wrong order: the list is read and written under it, so the last write is the newest.
var publishMu sync.Mutex

// publishTunnels writes the list of tunnels that start here where the person at the host can
// read it: the registry for the tray icon, a file for `headnode tunnels`. Failing to write only
// costs them the list, so it is never a reason to stop.
func publishTunnels() {
	publishMu.Lock()
	defer publishMu.Unlock()
	writeTunnels(tunnelLines())
}
