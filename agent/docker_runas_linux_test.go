package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/coder/websocket"

	"headnode/protocol"
)

// A docker session through a REAL helper process (see useRealHelper in
// transfer_runas_linux_test.go): the arguments, the pipes and the helper's own code are
// the real ones. Docker itself may or may not be on this machine, so the test only asks for
// an answer to come back for the request, whatever it says.
func TestDockerAsAnotherAccountThroughARealHelper(t *testing.T) {
	useRealHelper(t)
	rec := &recorder{}
	conn, _ := serveAsWebSocket(t, func(ctx context.Context, conn *websocket.Conn) {
		runDockerAs(ctx, conn, protocol.DockerParams{RunAs: "app1"}, rec.report)
	})

	resp := askDocker(t, conn, `{"id":7,"op":"containers"}`)
	if resp.ID != 7 {
		t.Errorf("answer = %+v, want the answer to request 7", resp)
	}
	if resp.OK == (resp.Error != "") {
		t.Errorf("answer = %+v: it must be either a success or a failure with its reason", resp)
	}
	// A read is never reported.
	if got := rec.all(); len(got) != 0 {
		t.Errorf("a read was reported: %+v", got)
	}
	conn.Close(websocket.StatusNormalClosure, "bye")
}

// A compose file that is there but that the account may not open is "unreadable", not
// "missing": the file of another account, which the drop-down is for (D-75). Saying it was
// missing sent a person looking for a file that was where it had always been.
func TestAnUnreadableComposeFileIsNotCalledMissing(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can open anything")
	}
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	compose := filepath.Join(dir, "docker-compose.yml")
	if err := os.WriteFile(compose, []byte("services: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0); err != nil { // the folder cannot be entered, as another account's home cannot
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })

	container := engineContainer{
		Names: []string{"/shop-web-1"},
		State: "running",
		Labels: map[string]string{
			labelComposeProject:     "shop",
			labelComposeWorkingDir:  dir,
			labelComposeConfigFiles: compose,
		},
	}
	stacks := stacksFromContainers([]engineContainer{container})
	if len(stacks) != 1 || len(stacks[0].MissingFiles) != 0 || len(stacks[0].UnreadableFiles) != 1 || stacks[0].UnreadableFiles[0] != compose {
		t.Fatalf("stacks = %+v, want the file unreadable and not missing", stacks)
	}
	err := checkStackFiles(stacks[0])
	if err == nil || !strings.Contains(err.Error(), "permission denied") || strings.Contains(err.Error(), "no longer exists") {
		t.Errorf("checkStackFiles = %v, want it to say permission was the problem", err)
	}
}

func TestDockerAsAnAccountNotOnTheListIsRefused(t *testing.T) {
	useRealHelper(t)
	for _, name := range []string{"root", "app2", "-u"} {
		conn, ctx := serveAsWebSocket(t, func(ctx context.Context, conn *websocket.Conn) {
			runDockerAs(ctx, conn, protocol.DockerParams{RunAs: name}, nil)
		})
		_, _, err := conn.Read(ctx)
		if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
			t.Errorf("as %q: %v, want a policy violation", name, err)
		}
	}
}
