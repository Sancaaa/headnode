package agent

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pointTunnelsFile makes `headnode tunnels` read a file of the test's own, in a folder that
// exists (the folder is what tells "no tunnels" from "no list"). The tests that use it go
// through fakeSystem, which skips them on Windows: the command is for Linux.
func pointTunnelsFile(t *testing.T) string {
	t.Helper()
	old := tunnelsFile
	t.Cleanup(func() { tunnelsFile = old })
	tunnelsFile = filepath.Join(t.TempDir(), "tunnels")
	return tunnelsFile
}

func TestTunnelsListsWhatTheAgentWrote(t *testing.T) {
	fakeSystem(t, false) // listing needs no root
	file := pointTunnelsFile(t)
	if err := os.WriteFile(file, []byte("127.0.0.1:8080 → db-01:5432\n127.0.0.1:9000\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := TunnelsCommand(nil, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"  127.0.0.1:8080 → db-01:5432\n", "  127.0.0.1:9000\n", "end at this host are not listed"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the list lacks %q:\n%s", want, out.String())
		}
	}
}

// No file in a folder that is there: the agent runs and has no tunnel. No folder: it cannot be
// told, and "no tunnels" would be a false comfort.
func TestTunnelsListWhenThereIsNothingOrNoList(t *testing.T) {
	fakeSystem(t, false)
	pointTunnelsFile(t)
	var out bytes.Buffer
	if err := TunnelsCommand(nil, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "No tunnel starts at this host.") {
		t.Errorf("an empty list:\n%s", out.String())
	}

	tunnelsFile = filepath.Join(t.TempDir(), "gone", "tunnels")
	out.Reset()
	if err := TunnelsCommand(nil, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "No list available") || strings.Contains(out.String(), "No tunnel starts") {
		t.Errorf("no folder:\n%s", out.String())
	}
}

func TestTunnelsStopSignalsTheAgentOnly(t *testing.T) {
	calls := fakeSystem(t, true)
	var out bytes.Buffer
	if err := TunnelsCommand([]string{"stop"}, &out); err != nil {
		t.Fatal(err)
	}
	// --kill-who=main: the shells and helpers the agent started must not get the signal.
	want := "kill --kill-who=main --signal=SIGUSR1 headnode-agent"
	if len(*calls) != 1 || (*calls)[0] != want {
		t.Errorf("systemctl calls = %q, want exactly %q", *calls, want)
	}
	if !strings.Contains(out.String(), "turns them on again in the dashboard") {
		t.Errorf("the person is not told that the tunnels stay closed:\n%s", out.String())
	}
}

func TestTunnelsStopNeedsRoot(t *testing.T) {
	calls := fakeSystem(t, false)
	if err := TunnelsCommand([]string{"stop"}, &bytes.Buffer{}); !errors.Is(err, errTunnelsNeedRoot) {
		t.Errorf("error = %v, want %v", err, errTunnelsNeedRoot)
	}
	if len(*calls) != 0 {
		t.Errorf("systemctl was called without root: %q", *calls)
	}
}

func TestTunnelsRefusesOtherArguments(t *testing.T) {
	calls := fakeSystem(t, true)
	for _, args := range [][]string{{"start"}, {"stop", "now"}, {"--help"}} {
		if err := TunnelsCommand(args, &bytes.Buffer{}); err == nil {
			t.Errorf("%q was accepted", args)
		}
	}
	if len(*calls) != 0 {
		t.Errorf("systemctl was called for a wrong command: %q", *calls)
	}
}
