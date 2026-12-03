//go:build !windows

package agent

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestWriteTunnelsReplacesAndRemoves(t *testing.T) {
	old := tunnelsFile
	t.Cleanup(func() { tunnelsFile = old })
	tunnelsFile = filepath.Join(t.TempDir(), "tunnels")

	writeTunnels([]string{"127.0.0.1:1 → a:1", "127.0.0.1:2"})
	got, err := os.ReadFile(tunnelsFile)
	if err != nil || string(got) != "127.0.0.1:1 → a:1\n127.0.0.1:2\n" {
		t.Fatalf("the file holds %q (%v)", got, err)
	}

	writeTunnels([]string{"127.0.0.1:3"})
	if got, _ := os.ReadFile(tunnelsFile); string(got) != "127.0.0.1:3\n" {
		t.Errorf("after the second write the file holds %q", got)
	}
	if _, err := os.Stat(tunnelsFile + ".tmp"); err == nil {
		t.Error("the temporary file was left behind")
	}

	writeTunnels(nil)
	if _, err := os.Stat(tunnelsFile); !os.IsNotExist(err) {
		t.Errorf("an empty list leaves the file in place (%v)", err)
	}
	writeTunnels(nil) // and doing it again is not a problem
}

// Without the folder (an agent started by hand, a unit from before tunnels) there is nowhere
// to write: nothing may happen, least of all a crash.
func TestWriteTunnelsWithoutAFolder(t *testing.T) {
	old := tunnelsFile
	t.Cleanup(func() { tunnelsFile = old })
	tunnelsFile = filepath.Join(t.TempDir(), "gone", "tunnels")
	writeTunnels([]string{"127.0.0.1:1"})
	if _, err := os.Stat(tunnelsFile); err == nil {
		t.Error("a file appeared in a folder that does not exist")
	}
}

// SIGUSR1 is how `sudo headnode tunnels stop` reaches the agent.
func TestSignalClosesTunnels(t *testing.T) {
	waitForNoListeners(t)
	resetTunnelStop(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	watchTunnelSignal(ctx) // registered when this returns, so the signal below cannot be early

	if err := syscall.Kill(os.Getpid(), syscall.SIGUSR1); err != nil {
		t.Fatal(err)
	}
	waitForCondition(t, "the stop to be recorded", tunnelStopPending)
}
