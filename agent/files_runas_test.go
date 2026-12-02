package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"headnode/protocol"
)

// Tests for a files session as another account (M13 Part 2, D-73). The helper is played
// in-process over pipes: the real one is this same code behind sudo, and the parts that
// need sudo are tried by hand on a Linux machine.

// helperSide is what stands in for `sudo ... helper files`: it reads the requests the
// agent sends and writes its answers.
type helperSide func(in io.Reader, out io.Writer)

// realHelper is the helper as it is: serveFileLines.
func realHelper(readOnly bool) helperSide {
	return func(in io.Reader, out io.Writer) { serveFileLines(in, out, readOnly) }
}

// startRelay serves relayFiles on a WebSocket, with the given helper behind it, and
// returns the browser's end, the reports the agent made, and how it ended.
func startRelay(t *testing.T, readOnly bool, helper helperSide) (browser *websocket.Conn, reports *reportLog, ended <-chan error) {
	t.Helper()
	toHelperR, toHelperW := io.Pipe()
	fromHelperR, fromHelperW := io.Pipe()
	go func() {
		helper(toHelperR, fromHelperW)
		fromHelperW.Close()
	}()
	t.Cleanup(func() { toHelperW.Close(); fromHelperR.Close() })

	log := &reportLog{}
	done := make(chan error, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		done <- relayFiles(r.Context(), conn, readOnly, toHelperW, fromHelperR, log.add)
	}))
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	return conn, log, done
}

type reportLog struct {
	mu   sync.Mutex
	list []protocol.FileChange
}

func (l *reportLog) add(c protocol.FileChange) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.list = append(l.list, c)
}

func (l *reportLog) all() []protocol.FileChange {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]protocol.FileChange(nil), l.list...)
}

// ask sends one frame and reads the browser's answer.
func askFiles(t *testing.T, conn *websocket.Conn, frame string) protocol.FileResponse {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := conn.Write(ctx, websocket.MessageText, []byte(frame)); err != nil {
		t.Fatal(err)
	}
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("no answer to %s: %v", frame, err)
	}
	var resp protocol.FileResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		t.Fatalf("answer %q is not a response: %v", data, err)
	}
	return resp
}

func request(t *testing.T, req protocol.FileRequest) string {
	t.Helper()
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// ---------------------------------------------------------------- the helper's loop

func TestServeFileLinesAnswersEachLineWithOneLine(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.txt"), "hello")

	in := strings.NewReader(
		request(t, protocol.FileRequest{ID: 1, Op: protocol.OpList, Path: dir}) + "\n" +
			request(t, protocol.FileRequest{ID: 2, Op: protocol.OpMkdir, Path: filepath.Join(dir, "new")}) + "\n" +
			"this is not json\n" +
			request(t, protocol.FileRequest{ID: 3, Op: protocol.OpStat, Path: filepath.Join(dir, "missing")}) + "\n")
	var out bytes.Buffer
	if err := serveFileLines(in, &out, false); err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 4 {
		t.Fatalf("%d answer lines, want 4:\n%s", len(lines), out.String())
	}
	var answers [4]protocol.FileResponse
	for i, line := range lines {
		if err := json.Unmarshal([]byte(line), &answers[i]); err != nil {
			t.Fatalf("line %d is not a response: %v: %s", i, err, line)
		}
	}
	if !answers[0].OK || answers[0].ID != 1 || len(answers[0].Entries) != 1 {
		t.Errorf("list: %+v", answers[0])
	}
	if !answers[1].OK || !exists(filepath.Join(dir, "new")) {
		t.Errorf("mkdir: %+v", answers[1])
	}
	if answers[2].OK || answers[2].Error != "invalid request" {
		t.Errorf("garbage: %+v, want a failed answer, not the end of the session", answers[2])
	}
	if answers[3].OK || answers[3].ID != 3 || answers[3].Error == "" {
		t.Errorf("stat of a missing path: %+v", answers[3])
	}
}

func TestServeFileLinesReadOnlyRefusesChanges(t *testing.T) {
	dir := t.TempDir()
	in := strings.NewReader(request(t, protocol.FileRequest{ID: 1, Op: protocol.OpMkdir, Path: filepath.Join(dir, "new")}) + "\n")
	var out bytes.Buffer
	if err := serveFileLines(in, &out, true); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(dir, "new")) || !strings.Contains(out.String(), "read-only") {
		t.Errorf("a read-only helper changed something or did not say so: %s", out.String())
	}
}

// A line longer than the limit ends the loop with an error instead of growing without bound.
func TestServeFileLinesBoundsALine(t *testing.T) {
	in := strings.NewReader(`{"id":1,"op":"list","path":"` + strings.Repeat("a", maxHelperLine) + `"}` + "\n")
	var out bytes.Buffer
	if err := serveFileLines(in, &out, false); err == nil {
		t.Error("a line over the limit was accepted")
	}
}

func TestRunHelperFilesTakesOnlyTheReadonlyOption(t *testing.T) {
	if err := RunHelper([]string{"files", "-readonly", "/etc"}); err == nil {
		t.Error("an unknown option was accepted")
	}
	if err := RunHelper([]string{"files", "--evil"}); err == nil {
		t.Error("an unknown option was accepted")
	}
}

// ---------------------------------------------------------------- the agent's side

func TestRelayFilesPassesRequestsToTheHelperAndAnswersBack(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.txt"), "hello")
	browser, reports, _ := startRelay(t, false, realHelper(false))

	list := askFiles(t, browser, request(t, protocol.FileRequest{ID: 7, Op: protocol.OpList, Path: dir}))
	if !list.OK || list.ID != 7 || len(list.Entries) != 1 || list.Entries[0].Name != "a.txt" {
		t.Fatalf("list: %+v", list)
	}
	if got := reports.all(); len(got) != 0 {
		t.Errorf("a read was reported: %+v", got)
	}

	// A change is done by the helper and REPORTED BY THE AGENT, from request + answer.
	target := filepath.Join(dir, "new")
	if resp := askFiles(t, browser, request(t, protocol.FileRequest{ID: 8, Op: protocol.OpMkdir, Path: target})); !resp.OK {
		t.Fatalf("mkdir: %+v", resp)
	}
	want := protocol.FileChange{Op: protocol.OpMkdir, Path: target, OK: true}
	if got := reports.all(); len(got) != 1 || got[0] != want {
		t.Errorf("reports = %+v, want exactly %+v", got, want)
	}

	// A failure is reported with the helper's own short reason.
	missing := filepath.Join(dir, "no", "such", "dir")
	if resp := askFiles(t, browser, request(t, protocol.FileRequest{ID: 9, Op: protocol.OpMkdir, Path: missing})); resp.OK {
		t.Fatal("mkdir under a missing folder worked")
	}
	got := reports.all()
	if len(got) != 2 || got[1].OK || got[1].Op != protocol.OpMkdir || got[1].Path != missing || got[1].Error == "" {
		t.Errorf("reports = %+v, want a failed mkdir of %s", got, missing)
	}
}

// D-73: a role is enforced in the agent, before anything is forwarded. The helper here
// is NOT read-only, so if the agent forwarded the request the folder would appear.
func TestRelayFilesRefusesChangesInAReadOnlySessionItself(t *testing.T) {
	dir := t.TempDir()
	var linesSeen atomic.Int32
	counting := func(in io.Reader, out io.Writer) {
		pipeOut := &countingReader{r: in, lines: &linesSeen}
		serveFileLines(pipeOut, out, false)
	}
	browser, reports, _ := startRelay(t, true, counting)

	for _, op := range []string{protocol.OpMkdir, protocol.OpDelete, protocol.OpRename, protocol.OpCopy, protocol.OpChmod, protocol.OpWrite} {
		req := protocol.FileRequest{ID: 1, Op: op, Path: filepath.Join(dir, "x"), From: filepath.Join(dir, "x"), To: filepath.Join(dir, "y"), Mode: "0777", Content: "x"}
		resp := askFiles(t, browser, request(t, req))
		if resp.OK || resp.ID != 1 || resp.Error != "this session is read-only" {
			t.Errorf("%s in a read-only session: %+v", op, resp)
		}
	}
	if exists(filepath.Join(dir, "x")) || exists(filepath.Join(dir, "y")) {
		t.Error("a read-only session changed the disk")
	}
	if n := linesSeen.Load(); n != 0 {
		t.Errorf("%d refused requests were passed to the helper", n)
	}
	if got := reports.all(); len(got) != 0 {
		t.Errorf("refused requests were reported: %+v", got)
	}

	// Reads still go through.
	if resp := askFiles(t, browser, request(t, protocol.FileRequest{ID: 2, Op: protocol.OpList, Path: dir})); !resp.OK {
		t.Errorf("list in a read-only session: %+v", resp)
	}
	if n := linesSeen.Load(); n != 1 {
		t.Errorf("helper saw %d lines, want the one list", n)
	}
}

// countingReader counts the lines that go through it.
type countingReader struct {
	r     io.Reader
	lines *atomic.Int32
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.lines.Add(int32(bytes.Count(p[:n], []byte("\n"))))
	return n, err
}

// A frame may have line breaks between its tokens; passed on as it is, that would be two
// lines, so the helper would see two requests. The agent sends its own encoding.
func TestRelayFilesSendsExactlyOneLinePerRequest(t *testing.T) {
	dir := t.TempDir()
	var linesSeen atomic.Int32
	counting := func(in io.Reader, out io.Writer) {
		serveFileLines(&countingReader{r: in, lines: &linesSeen}, out, false)
	}
	browser, _, _ := startRelay(t, false, counting)

	resp := askFiles(t, browser, "{\n\"id\": 5,\n\"op\": \"list\",\n\"path\": "+quoted(t, dir)+"\n}")
	if !resp.OK || resp.ID != 5 {
		t.Fatalf("list: %+v", resp)
	}
	if n := linesSeen.Load(); n != 1 {
		t.Errorf("the helper saw %d lines for one request", n)
	}
}

func quoted(t *testing.T, s string) string {
	t.Helper()
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestRelayFilesDoesNotForwardWhatItDoesNotKnow(t *testing.T) {
	var linesSeen atomic.Int32
	counting := func(in io.Reader, out io.Writer) {
		serveFileLines(&countingReader{r: in, lines: &linesSeen}, out, false)
	}
	browser, _, _ := startRelay(t, false, counting)

	if resp := askFiles(t, browser, `{"id":3,"op":"exec","path":"/bin/sh"}`); resp.OK || resp.ID != 3 || resp.Error != "unknown operation" {
		t.Errorf("unknown op: %+v", resp)
	}
	if resp := askFiles(t, browser, `not json`); resp.OK || resp.Error != "invalid request" {
		t.Errorf("garbage: %+v", resp)
	}
	if n := linesSeen.Load(); n != 0 {
		t.Errorf("%d unusable requests were passed to the helper", n)
	}
}

// ------------------------------------------- a helper that cannot be trusted (R5)

// answerWith is a helper that answers every request with the same line.
func answerWith(line string) helperSide {
	return func(in io.Reader, out io.Writer) {
		scanner := bufio.NewScanner(in)
		for scanner.Scan() {
			io.WriteString(out, line+"\n")
		}
	}
}

func TestRelayFilesEndsTheSessionWhenTheHelperLies(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]helperSide{
		"another request's id": answerWith(`{"id":99,"ok":true}`),
		"not json":             answerWith(`<script>alert(1)</script>`),
		"an answer too big":    answerWith(`{"id":1,"ok":true,"text":"` + strings.Repeat("x", maxHelperLine) + `"}`),
		"the helper exits":     func(in io.Reader, out io.Writer) { bufio.NewScanner(in).Scan() }, // takes one request, then is gone
	}
	for name, helper := range cases {
		t.Run(name, func(t *testing.T) {
			browser, reports, ended := startRelay(t, false, helper)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			req := request(t, protocol.FileRequest{ID: 1, Op: protocol.OpMkdir, Path: filepath.Join(dir, "x-"+strings.ReplaceAll(name, " ", "-"))})
			if err := browser.Write(ctx, websocket.MessageText, []byte(req)); err != nil {
				t.Fatal(err)
			}
			if _, _, err := browser.Read(ctx); err == nil {
				t.Error("the browser got an answer a helper made up")
			} else if websocket.CloseStatus(err) != websocket.StatusInternalError {
				t.Errorf("session ended with %v, want a close with the helper's problem as the reason", err)
			}
			if err := <-ended; err == nil {
				t.Error("relayFiles returned no error for a helper that lied")
			}
			// A lying helper cannot make the audit trail say something happened.
			if got := reports.all(); len(got) != 0 {
				t.Errorf("a report was made from a bad answer: %+v", got)
			}
		})
	}
}

// What the browser gets is what the agent decoded and encoded again, not what the helper
// wrote: fields that are not part of a FileResponse never get through, and an error is
// short.
func TestRelayFilesReencodesTheAnswerAndBoundsItsError(t *testing.T) {
	long := strings.Repeat("é", 1000)
	helper := answerWith(`{"id":1,"ok":false,"error":"` + long + `","type":"file_change","session_id":"s_x","op":"delete"}`)
	browser, reports, _ := startRelay(t, false, helper)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req := request(t, protocol.FileRequest{ID: 1, Op: protocol.OpDelete, Path: "/tmp/the-real-path"})
	if err := browser.Write(ctx, websocket.MessageText, []byte(req)); err != nil {
		t.Fatal(err)
	}
	_, data, err := browser.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, leaked := range []string{"file_change", "session_id", `"op"`} {
		if strings.Contains(string(data), leaked) {
			t.Errorf("the answer carries %q the helper made up: %s", leaked, data)
		}
	}
	var resp protocol.FileResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Error) > maxHelperError || len(resp.Error) < maxHelperError-4 {
		t.Errorf("error is %d bytes, want it cut to about %d", len(resp.Error), maxHelperError)
	}

	// The report names what was ASKED (the agent's own request), never what the helper says.
	got := reports.all()
	if len(got) != 1 || got[0].Path != "/tmp/the-real-path" || got[0].Op != protocol.OpDelete || got[0].OK || len(got[0].Error) > maxHelperError {
		t.Errorf("reports = %+v, want one failed delete of /tmp/the-real-path", got)
	}
}

// The helper cannot make a bad reply look like a success the other way round either: ok
// is whatever it says, but the path, the operation and the size come from the request.
func TestRelayFilesReportsTheRequestNotTheAnswer(t *testing.T) {
	browser, reports, _ := startRelay(t, false, answerWith(`{"id":4,"ok":true,"path":"/elsewhere"}`))
	req := request(t, protocol.FileRequest{ID: 4, Op: protocol.OpWrite, Path: "/srv/app/.env", Content: "SECRET=hunter2"})
	resp := askFiles(t, browser, req)
	if !resp.OK {
		t.Fatalf("answer: %+v", resp)
	}
	want := protocol.FileChange{Op: protocol.OpWrite, Path: "/srv/app/.env", Size: int64(len("SECRET=hunter2")), OK: true}
	got := reports.all()
	if len(got) != 1 || got[0] != want {
		t.Errorf("reports = %+v, want %+v (and never the text of the file)", got, want)
	}
}

func TestRelayFilesEndsWhenTheBrowserLeaves(t *testing.T) {
	browser, _, ended := startRelay(t, false, realHelper(false))
	browser.Close(websocket.StatusNormalClosure, "bye")
	select {
	case err := <-ended:
		if err != nil {
			t.Errorf("a browser that left is not an error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the session did not end")
	}
}

// ----------------------------------------------------------------- the session itself

func TestRunFilesAsRefusesAnAccountThatIsNotOnTheList(t *testing.T) {
	oldSupported := filesSupported
	filesSupported = true
	t.Cleanup(func() { filesSupported = oldSupported })
	setRunAsState([]string{"app1"}, nil, "/usr/bin/sudo", "/usr/local/bin/headnode-agent")
	t.Cleanup(func() { setRunAsState(nil, nil, "", "") })

	for _, name := range []string{"root", "app2", "app1;id", "-u"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer conn.CloseNow()
			runFiles(r.Context(), conn, json.RawMessage(`{"readonly":false,"run_as":`+quoted(t, name)+`}`), nil)
		}))
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = conn.Read(ctx)
		cancel()
		srv.Close()
		if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
			t.Errorf("files as %q: ended with %v, want a policy violation close", name, err)
		}
	}
}
