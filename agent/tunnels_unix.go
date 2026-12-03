//go:build !windows

package agent

import (
	"context"
	"os"
	"os/signal"
	"strings"
	"syscall"
)

// writeTunnels leaves the list of tunnels that start here in tunnelsFile, for
// `headnode tunnels` (D-78). Failing to write only costs the person the list (the folder is
// not there when the agent runs by hand, or under a unit from before tunnels), so errors are
// not worth stopping the agent for.
func writeTunnels(lines []string) {
	if len(lines) == 0 {
		os.Remove(tunnelsFile) // no file says "none" as plainly as an empty one
		return
	}
	// Written beside the file and renamed over it, so a person reading it at that moment
	// sees the old list or the new one, never half of one.
	tmp := tunnelsFile + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return
	}
	if err := os.Rename(tmp, tunnelsFile); err != nil {
		os.Remove(tmp)
	}
}

// watchTunnelSignal closes all tunnels when the agent gets SIGUSR1, which is what
// `sudo headnode tunnels stop` sends it through systemd (D-78). A signal, because nothing else
// reaches a running agent: it listens on no port of its own (D-35), and a signal can only be
// sent by root or by the account the agent itself runs as.
func watchTunnelSignal(ctx context.Context) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGUSR1)
	go func() {
		defer signal.Stop(signals)
		for {
			select {
			case <-ctx.Done():
				return
			case <-signals:
				closeTunnelsAtHost()
			}
		}
	}()
}
