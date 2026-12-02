package agent

import (
	"context"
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
