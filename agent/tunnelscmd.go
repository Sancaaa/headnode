package agent

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// `headnode tunnels` and `sudo headnode tunnels stop` (D-78): what a person at a Linux host
// can do about the tunnels without the dashboard. Windows has the tray icon instead. The
// code is built everywhere, so that its text and its choices are tested on the Windows
// laptop too; only the agent's side of it (tunnels_unix.go) is Linux.

// tunnelsFile is where the running agent lists the tunnels that start at this host, one per
// line. It is in /run/headnode-agent, which the unit's RuntimeDirectory makes for the account
// the agent runs as and removes when the service stops, so a list that is not true any more
// cannot outlive the agent. A variable only so that a test can point it at a temporary folder.
var tunnelsFile = "/run/headnode-agent/tunnels"

var errTunnelsNeedRoot = errors.New("closing the tunnels needs root: run this with sudo")

// TunnelsCommand is `headnode tunnels`: with no argument it lists the tunnels that start at
// this host, and with `stop` it closes all of them.
func TunnelsCommand(args []string, out io.Writer) error {
	if runtime.GOOS == "windows" {
		return errors.New("on Windows, use the headnode tray icon: Close all tunnels")
	}
	switch {
	case len(args) == 0:
		return listTunnels(out)
	case len(args) == 1 && args[0] == "stop":
		return stopTunnels(out)
	default:
		return errors.New("usage: headnode tunnels [stop]")
	}
}

func listTunnels(out io.Writer) error {
	data, err := os.ReadFile(tunnelsFile)
	if errors.Is(err, os.ErrNotExist) {
		if _, statErr := os.Stat(filepath.Dir(tunnelsFile)); statErr != nil {
			// No folder: the agent is not running, or it was installed before tunnels existed and
			// its unit does not make the folder. Not the same as "no tunnels", and saying so
			// would be a false comfort.
			fmt.Fprintln(out, "No list available: the agent is not running, or its service was installed before tunnels existed (install it again to update it).")
			fmt.Fprintln(out, "`sudo headnode tunnels stop` works either way.")
			return nil
		}
		data, err = nil, nil // the agent removes the file when its list is empty
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", tunnelsFile, err)
	}
	var lines []string
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		fmt.Fprintln(out, "No tunnel starts at this host.")
	} else {
		fmt.Fprintln(out, "Tunnels that start at this host:")
		for _, line := range lines {
			fmt.Fprintln(out, "  "+line)
		}
	}
	// The agent cannot tell which of its ordinary connections are the end of a tunnel, so
	// those are not listed. Stopping closes them too.
	fmt.Fprintln(out, "Tunnels that end at this host are not listed. `sudo headnode tunnels stop` closes those as well.")
	return nil
}

// stopTunnels asks the running agent to close every tunnel. The agent handles the signal on
// its own (it also has to tell the server that they must stay closed), so this only sends it.
func stopTunnels(out io.Writer) error {
	if !isRoot() {
		return errTunnelsNeedRoot
	}
	// --kill-who=main: only the agent itself, not the shells and helpers it started. The
	// arguments are passed separately, never joined into a shell command.
	if err := systemctl("kill", "--kill-who=main", "--signal=SIGUSR1", serviceName); err != nil {
		return err
	}
	fmt.Fprintln(out, "Asked headnode-agent to close all tunnels at this host.")
	fmt.Fprintln(out, "They stay closed until someone turns them on again in the dashboard.")
	return nil
}
