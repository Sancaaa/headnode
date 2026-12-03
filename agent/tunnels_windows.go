//go:build windows

package agent

import (
	"context"

	"golang.org/x/sys/windows/registry"
)

// The tunnels that start at this host, for the tray icon (D-78): a list of lines in the
// registry, in the same key as the connection status (status_windows.go, D-63), value
// Tunnels. Written by the agent, which is the one that knows them, and read by the icon,
// for the same reasons as the status: only administrators and the system may write there,
// and every user may read.
const tunnelsValue = "Tunnels"

// writeTunnels records the lines. Failing to write only costs the icon its list, so errors
// are not worth stopping the agent for.
func writeTunnels(lines []string) {
	key, _, err := registry.CreateKey(registry.LOCAL_MACHINE, statusKey, registry.SET_VALUE)
	if err != nil {
		return // not the service
	}
	defer key.Close()
	if len(lines) == 0 {
		key.DeleteValue(tunnelsValue) // no value at all says "none" more plainly than an empty one
		return
	}
	key.SetStringsValue(tunnelsValue, lines)
}

// readTunnels returns what writeTunnels last wrote, or nothing.
func readTunnels() []string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, statusKey, registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer key.Close()
	lines, _, err := key.GetStringsValue(tunnelsValue)
	if err != nil {
		return nil
	}
	return lines
}

// watchTunnelSignal is for Linux, where `sudo headnode tunnels stop` reaches the agent as a
// signal. On Windows the tray icon sends a service control code instead (service_windows.go).
func watchTunnelSignal(ctx context.Context) {}
