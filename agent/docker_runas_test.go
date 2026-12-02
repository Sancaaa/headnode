package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"headnode/protocol"
)

// Tests for the Docker tab as another account (D-75). The helper is played in-process over
// pipes, on a fake Docker Engine; the real one is this same code behind sudo.

// fakeDockerSocket is a fake engine with the stack "shop", and returns where it listens.
func fakeDockerSocket(t *testing.T) string {
	t.Helper()
	enableDocker(t)
	dir := t.TempDir()
	composeFile := filepath.Join(dir, "compose.yml")
	if err := os.WriteFile(composeFile, []byte("services: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	socket, _ := startFakeEngine(t, engineWith(composeFile, filepath.Join(dir, "deleted.yml")))
	return socket
}

// dockerHelper stands in for `sudo ... helper docker`.
type dockerHelper func(in io.Reader, out io.Writer)

func realDockerHelper(socket string) dockerHelper {
	return func(in io.Reader, out io.Writer) { serveDockerLines(context.Background(), in, out, socket) }
}

// startDockerRelay serves relayDocker on a WebSocket with the given helper behind it, and
// returns the browser's end and how the session ended.
func startDockerRelay(t *testing.T, report func(protocol.DockerChange), helper dockerHelper) (*websocket.Conn, <-chan error) {
	t.Helper()
	toHelperR, toHelperW := io.Pipe()
	fromHelperR, fromHelperW := io.Pipe()
	go func() {
		helper(toHelperR, fromHelperW)
		fromHelperW.Close()
	}()
	t.Cleanup(func() { toHelperW.Close(); fromHelperR.Close() })

	done := make(chan error, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		done <- relayDocker(r.Context(), conn, toHelperW, fromHelperR, report)
	}))
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	conn.SetReadLimit(1 << 20)
	return conn, done
}

func sendDocker(t *testing.T, conn *websocket.Conn, frame string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := conn.Write(ctx, websocket.MessageText, []byte(frame)); err != nil {
		t.Fatal(err)
	}
}

func readDocker(t *testing.T, conn *websocket.Conn) protocol.DockerResponse {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("no answer: %v", err)
	}
	var resp protocol.DockerResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		t.Fatalf("answer %q is not a response: %v", data, err)
	}
	return resp
}

func askDocker(t *testing.T, conn *websocket.Conn, frame string) protocol.DockerResponse {
	t.Helper()
	sendDocker(t, conn, frame)
	return readDocker(t, conn)
}

// ---------------------------------------------------------------- the helper's loop

func TestServeDockerLinesAnswersEachRequestWithOneLine(t *testing.T) {
	socket := fakeDockerSocket(t)
	in := strings.NewReader(`{"id":1,"op":"containers"}` + "\n" + `{"id":2,"op":"stop","container":"bad name"}` + "\n" + `not json` + "\n")
	var out bytes.Buffer
	if err := serveDockerLines(context.Background(), in, &out, socket); err != nil {
		t.Fatal(err)
	}
	answers := map[int64]helperDockerAnswer{}
	scanner := bufio.NewScanner(&out)
	for scanner.Scan() {
		var a helperDockerAnswer
		if err := json.Unmarshal(scanner.Bytes(), &a); err != nil {
			t.Fatalf("%q is not an answer: %v", scanner.Text(), err)
		}
		answers[a.ID] = a
	}
	if len(answers) != 3 { // the garbage line is answered too, with id 0
		t.Fatalf("answers = %+v, want three", answers)
	}
	if a := answers[1]; !a.OK || len(a.Containers) != 3 || a.Refused {
		t.Errorf("containers: %+v", a)
	}
	// Refused before Docker was asked, and marked so: the agent does not report those.
	if a := answers[2]; a.OK || !a.Refused {
		t.Errorf("a bad name: %+v, want a refusal marked as one", a)
	}
	if a := answers[0]; a.OK || a.Error != "invalid request" || !a.Refused {
		t.Errorf("garbage: %+v", a)
	}
}

// ---------------------------------------------------------------- the agent's side

func TestRelayDockerAnswersAndReportsChangesItself(t *testing.T) {
	socket := fakeDockerSocket(t)
	rec := &recorder{}
	browser, _ := startDockerRelay(t, rec.report, realDockerHelper(socket))

	if resp := askDocker(t, browser, `{"id":1,"op":"containers"}`); !resp.OK || resp.ID != 1 || len(resp.Containers) != 3 {
		t.Fatalf("containers: %+v", resp)
	}
	if got := rec.all(); len(got) != 0 {
		t.Errorf("a read was reported: %+v", got)
	}

	// A change that worked, reported by the agent from the request and the answer.
	if resp := askDocker(t, browser, `{"id":2,"op":"stop","container":"web"}`); !resp.OK {
		t.Fatalf("stop: %+v", resp)
	}
	if got := rec.all(); len(got) != 1 || got[0] != (protocol.DockerChange{Op: "stop", Command: "docker stop web", OK: true}) {
		t.Errorf("reports = %+v", got)
	}

	// Docker's own refusal is a change that was tried: reported, with Docker's words.
	resp := askDocker(t, browser, `{"id":3,"op":"remove","container":"web"}`)
	if resp.OK || resp.Error != dockerRefusal {
		t.Fatalf("remove: %+v", resp)
	}
	got := rec.all()
	if len(got) != 2 || got[1].Op != "remove" || got[1].OK || got[1].Error != dockerRefusal || got[1].Command != "docker rm web" {
		t.Errorf("reports = %+v", got)
	}
}

// A compose stack is acted on by the helper, which is the account that can read its files:
// this is what D-75 is for, and the command and its failure are reported like any change.
func TestRelayDockerRunsAStackActionAndReportsIt(t *testing.T) {
	socket := fakeDockerSocket(t)
	old := runDockerCLI
	var ran atomic.Int32
	runDockerCLI = func(ctx context.Context, args []string) (string, error) { ran.Add(1); return "restarted", nil }
	t.Cleanup(func() { runDockerCLI = old })
	rec := &recorder{}
	browser, _ := startDockerRelay(t, rec.report, realDockerHelper(socket))

	resp := askDocker(t, browser, `{"id":1,"op":"stack","project":"shop","action":"restart"}`)
	if !resp.OK || resp.Output != "restarted" || !strings.Contains(resp.Command, "compose -p shop") || ran.Load() != 1 {
		t.Fatalf("stack restart: %+v (compose ran %d times)", resp, ran.Load())
	}
	if got := rec.all(); len(got) != 1 || got[0].Op != "stack" || !got[0].OK || got[0].Command != resp.Command {
		t.Errorf("reports = %+v", got)
	}

	// Refused by the helper before Docker (an unknown stack): not a change that was tried.
	rec2 := &recorder{}
	browser2, _ := startDockerRelay(t, rec2.report, realDockerHelper(socket))
	if resp := askDocker(t, browser2, `{"id":1,"op":"stack","project":"nope","action":"down"}`); resp.OK || resp.Error == "" {
		t.Errorf("an unknown stack: %+v", resp)
	}
	if got := rec2.all(); len(got) != 0 {
		t.Errorf("a refusal was reported as a change: %+v", got)
	}
}

// What the helper would refuse is refused by the agent, and never passed on.
func TestRelayDockerChecksRequestsBeforeTheHelperSeesThem(t *testing.T) {
	var linesSeen atomic.Int32
	counting := func(in io.Reader, out io.Writer) {
		scanner := bufio.NewScanner(in)
		for scanner.Scan() {
			linesSeen.Add(1)
		}
	}
	rec := &recorder{}
	browser, _ := startDockerRelay(t, rec.report, counting)

	for name, frame := range map[string]string{
		"a bad name":        `{"id":1,"op":"stop","container":"a b; rm -rf /"}`,
		"an unknown op":     `{"id":2,"op":"exec","container":"web"}`,
		"no stack project":  `{"id":3,"op":"stack","action":"down"}`,
		"a bad image id":    `{"id":4,"op":"remove_image","image":"nginx"}`,
		"garbage":           `not json`,
		"a bad prune what":  `{"id":5,"op":"prune","what":"everything"}`,
		"too many log rows": `{"id":6,"op":"logs","container":"web","tail":999999}`,
	} {
		if resp := askDocker(t, browser, frame); resp.OK || resp.Error == "" {
			t.Errorf("%s: %+v, want a refusal", name, resp)
		}
	}
	if n := linesSeen.Load(); n != 0 {
		t.Errorf("%d refused requests were passed to the helper", n)
	}
	if got := rec.all(); len(got) != 0 {
		t.Errorf("refusals were reported: %+v", got)
	}
}

// A line break inside a frame would be a second request: the helper gets the agent's own
// encoding, one line.
func TestRelayDockerSendsExactlyOneLinePerRequest(t *testing.T) {
	socket := fakeDockerSocket(t)
	var linesSeen atomic.Int32
	helper := func(in io.Reader, out io.Writer) {
		serveDockerLines(context.Background(), countingLines{r: in, n: &linesSeen}, out, socket)
	}
	browser, _ := startDockerRelay(t, nil, helper)
	if resp := askDocker(t, browser, "{\n\"id\": 4,\n\"op\": \"containers\"\n}"); !resp.OK || resp.ID != 4 {
		t.Fatalf("containers: %+v", resp)
	}
	if n := linesSeen.Load(); n != 1 {
		t.Errorf("the helper saw %d lines for one request", n)
	}
}

type countingLines struct {
	r io.Reader
	n *atomic.Int32
}

func (c countingLines) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n.Add(int32(bytes.Count(p[:n], []byte("\n"))))
	return n, err
}

// Requests run at the same time, so answers come back in any order: each finds its own.
func TestRelayDockerMatchesAnswersToRequestsInAnyOrder(t *testing.T) {
	helper := func(in io.Reader, out io.Writer) {
		scanner := bufio.NewScanner(in)
		var ids []int64
		for len(ids) < 2 && scanner.Scan() {
			var req protocol.DockerRequest
			json.Unmarshal(scanner.Bytes(), &req)
			ids = append(ids, req.ID)
		}
		for i := len(ids) - 1; i >= 0; i-- { // the second is answered first
			line, _ := json.Marshal(helperDockerAnswer{DockerResponse: protocol.DockerResponse{ID: ids[i], OK: true, Logs: "answer to " + string(rune('0'+ids[i]))}})
			out.Write(append(line, '\n'))
		}
	}
	browser, _ := startDockerRelay(t, nil, helper)
	sendDocker(t, browser, `{"id":1,"op":"containers"}`)
	sendDocker(t, browser, `{"id":2,"op":"images"}`)

	first, second := readDocker(t, browser), readDocker(t, browser)
	if first.ID != 2 || second.ID != 1 || first.Logs != "answer to 2" || second.Logs != "answer to 1" {
		t.Errorf("answers = %+v then %+v, want 2 and then 1", first, second)
	}
}

func TestRelayDockerRefusesARequestIdThatIsStillInUse(t *testing.T) {
	asked := make(chan struct{}, 2)
	release := make(chan struct{})
	var linesSeen atomic.Int32
	helper := func(in io.Reader, out io.Writer) {
		scanner := bufio.NewScanner(in)
		for scanner.Scan() {
			linesSeen.Add(1)
			asked <- struct{}{}
			<-release
			line, _ := json.Marshal(helperDockerAnswer{DockerResponse: protocol.DockerResponse{ID: 1, OK: true}})
			out.Write(append(line, '\n'))
		}
	}
	browser, _ := startDockerRelay(t, nil, helper)
	sendDocker(t, browser, `{"id":1,"op":"containers"}`)
	<-asked
	resp := askDocker(t, browser, `{"id":1,"op":"images"}`) // the same id, while the first is unanswered
	if resp.OK || !strings.Contains(resp.Error, "already in use") {
		t.Errorf("a repeated id: %+v", resp)
	}
	close(release)
	if first := readDocker(t, browser); !first.OK || first.ID != 1 {
		t.Errorf("the first request's answer: %+v", first)
	}
	if n := linesSeen.Load(); n != 1 {
		t.Errorf("the helper saw %d requests, want 1", n)
	}
}

// Closing the tab in the middle of a change does not lose its audit line: the helper
// finishes, and the agent reports the answer when it comes.
func TestRelayDockerReportsAChangeThatFinishesAfterTheBrowserLeft(t *testing.T) {
	asked := make(chan struct{})
	release := make(chan struct{})
	helper := func(in io.Reader, out io.Writer) {
		scanner := bufio.NewScanner(in)
		if !scanner.Scan() {
			return
		}
		close(asked)
		<-release // the compose down takes its time
		line, _ := json.Marshal(helperDockerAnswer{DockerResponse: protocol.DockerResponse{ID: 1, OK: true, Command: "docker compose -p shop down"}})
		out.Write(append(line, '\n'))
		io.Copy(io.Discard, in) // until the agent closes the input
	}
	rec := &recorder{}
	browser, ended := startDockerRelay(t, rec.report, helper)
	sendDocker(t, browser, `{"id":1,"op":"stack","project":"shop","action":"down"}`)
	<-asked
	browser.Close(websocket.StatusNormalClosure, "bye")
	time.Sleep(100 * time.Millisecond) // the agent notices that the browser left
	close(release)

	select {
	case err := <-ended:
		if err != nil {
			t.Errorf("a browser that left is not an error: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the session did not end")
	}
	if got := rec.all(); len(got) != 1 || got[0].Op != "stack" || !got[0].OK || got[0].Command != "docker compose -p shop down" {
		t.Errorf("reports = %+v, want the finished change", got)
	}
}

// ------------------------------------------- a helper that cannot be trusted

func TestRelayDockerEndsTheSessionWhenTheHelperLies(t *testing.T) {
	cases := map[string]string{
		"an answer to a request nobody made": `{"id":99,"ok":true}`,
		"not json":                           `<script>alert(1)</script>`,
	}
	for name, line := range cases {
		t.Run(name, func(t *testing.T) {
			helper := func(in io.Reader, out io.Writer) {
				scanner := bufio.NewScanner(in)
				for scanner.Scan() {
					io.WriteString(out, line+"\n")
				}
			}
			rec := &recorder{}
			browser, ended := startDockerRelay(t, rec.report, helper)
			sendDocker(t, browser, `{"id":1,"op":"stop","container":"web"}`)

			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_, _, err := browser.Read(ctx)
			if websocket.CloseStatus(err) != websocket.StatusInternalError {
				t.Errorf("session ended with %v, want a close with the helper's problem as the reason", err)
			}
			if err := <-ended; err == nil {
				t.Error("relayDocker returned no error for a helper that lied")
			}
			if got := rec.all(); len(got) != 0 {
				t.Errorf("a report was made from a bad answer: %+v", got)
			}
		})
	}
}

// The helper cannot make the audit trail say something else: the operation is the one the
// agent remembered for that id, whatever the helper's answer claims.
func TestRelayDockerReportsTheOperationThatWasAskedNotWhatTheAnswerSays(t *testing.T) {
	helper := func(in io.Reader, out io.Writer) {
		scanner := bufio.NewScanner(in)
		for scanner.Scan() {
			io.WriteString(out, `{"id":1,"ok":true,"command":"docker stop web","op":"prune","path":"/etc/passwd"}`+"\n")
		}
	}
	rec := &recorder{}
	browser, _ := startDockerRelay(t, rec.report, helper)
	resp := askDocker(t, browser, `{"id":1,"op":"stop","container":"web"}`)
	if !resp.OK {
		t.Fatalf("answer: %+v", resp)
	}
	if got := rec.all(); len(got) != 1 || got[0].Op != "stop" {
		t.Errorf("reports = %+v, want a stop", got)
	}
}
