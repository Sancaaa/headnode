package agent

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"

	"headnode/protocol"
)

// These tests run the agent's side of run-as against a REAL helper process: sudo is a
// script that drops its own arguments (-n -u NAME --) and runs what is left, and the
// program it runs is this test binary, which TestMain turns into `headnode-agent helper`.
// So the arguments, the pipes, the exit status and the helper's own code are the real
// ones; only the change of account is missing, and that is sudo's.

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "helper" {
		if err := RunHelper(os.Args[2:]); err != nil {
			os.Stderr.WriteString("helper: " + err.Error() + "\n")
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// useRealHelper makes helperCmd start this test binary as the helper of "app1".
func useRealHelper(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("the helper refuses to run as root, and so does this test")
	}
	dir := t.TempDir()
	fakeSudo := filepath.Join(dir, "sudo")
	if err := os.WriteFile(fakeSudo, []byte("#!/bin/sh\nshift 4\nexec \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	setRunAsState([]string{"app1"}, nil, fakeSudo, exe)
	t.Cleanup(func() { setRunAsState(nil, nil, "", "") })
}

// serveAsWebSocket runs fn on the agent's end of a WebSocket and returns the server's end.
func serveAsWebSocket(t *testing.T, fn func(ctx context.Context, conn *websocket.Conn)) (*websocket.Conn, context.Context) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		fn(r.Context(), conn)
	}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	conn.SetReadLimit(1 << 20)
	return conn, ctx
}

// readDownload reads a whole download session: the header, the bytes and how it ended.
func readDownload(t *testing.T, ctx context.Context, conn *websocket.Conn) (head protocol.DownloadHeader, body []byte, end error) {
	t.Helper()
	kind, data, err := conn.Read(ctx)
	if err != nil {
		return head, nil, err
	}
	if kind != websocket.MessageText || json.Unmarshal(data, &head) != nil {
		t.Fatalf("first frame %v %q is not a header", kind, data)
	}
	var buf bytes.Buffer
	for {
		kind, data, err := conn.Read(ctx)
		if err != nil {
			return head, buf.Bytes(), err
		}
		if kind != websocket.MessageBinary {
			t.Fatalf("a %v frame after the header", kind)
		}
		buf.Write(data)
	}
}

func TestDownloadAsAnotherAccountPassesTheBytesOn(t *testing.T) {
	useRealHelper(t)
	content := bytes.Repeat([]byte("0123456789abcdef"), 20000)
	path := filepath.Join(t.TempDir(), "data.bin")
	write(t, path, string(content))

	conn, ctx := serveAsWebSocket(t, func(ctx context.Context, conn *websocket.Conn) {
		runDownloadAs(ctx, conn, protocol.DownloadParams{Path: path, RunAs: "app1"})
	})
	head, body, end := readDownload(t, ctx, conn)
	if websocket.CloseStatus(end) != websocket.StatusNormalClosure {
		t.Fatalf("ended with %v, want a normal close", end)
	}
	if head.Name != "data.bin" || head.Size != int64(len(content)) || !bytes.Equal(body, content) {
		t.Errorf("header %+v, %d bytes (want %d)", head, len(body), len(content))
	}
}

func TestDownloadOfAFolderAsAnotherAccountIsAZip(t *testing.T) {
	useRealHelper(t)
	dir := filepath.Join(t.TempDir(), "site")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "index.html"), "<h1>hi</h1>")

	conn, ctx := serveAsWebSocket(t, func(ctx context.Context, conn *websocket.Conn) {
		runDownloadAs(ctx, conn, protocol.DownloadParams{Path: dir, RunAs: "app1"})
	})
	head, body, end := readDownload(t, ctx, conn)
	if websocket.CloseStatus(end) != websocket.StatusNormalClosure || head.Name != "site.zip" || head.Size != -1 {
		t.Fatalf("header %+v, ended with %v", head, end)
	}
	if _, err := zip.NewReader(bytes.NewReader(body), int64(len(body))); err != nil {
		t.Errorf("not a zip: %v", err)
	}
}

// A file the account cannot read is refused with the operating system's own words, so
// the server can answer the browser the way it does for any download.
func TestDownloadAsAnotherAccountClosesWithTheReasonWhenTheFileCannotBeRead(t *testing.T) {
	useRealHelper(t)
	missing := filepath.Join(t.TempDir(), "missing")
	for _, path := range []string{missing, "relative/path"} {
		conn, ctx := serveAsWebSocket(t, func(ctx context.Context, conn *websocket.Conn) {
			runDownloadAs(ctx, conn, protocol.DownloadParams{Path: path, RunAs: "app1"})
		})
		_, _, err := conn.Read(ctx)
		var closed websocket.CloseError
		if !errors.As(err, &closed) || closed.Code != websocket.StatusInternalError || closed.Reason == "" {
			t.Errorf("%s: got %v, want a close with code 1011 and a reason", path, err)
			continue
		}
		if path == missing && !strings.Contains(closed.Reason, "no such file") {
			t.Errorf("reason = %q, want the system's 'no such file'", closed.Reason)
		}
	}
}

func TestDownloadAsAnAccountNotOnTheListIsRefused(t *testing.T) {
	useRealHelper(t)
	for _, name := range []string{"root", "app2", "-u"} {
		conn, ctx := serveAsWebSocket(t, func(ctx context.Context, conn *websocket.Conn) {
			runDownloadAs(ctx, conn, protocol.DownloadParams{Path: "/etc/hostname", RunAs: name})
		})
		_, _, err := conn.Read(ctx)
		if websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
			t.Errorf("as %q: %v, want a policy violation", name, err)
		}
	}
}

// ---------------------------------------------------------------- fetch as another account

func TestFetchAsAnotherAccountIsSavedByTheHelper(t *testing.T) {
	useRealHelper(t)
	body := "the program " + strings.Repeat("x", 300000)
	_, cfg := fileServer(t, body)
	dest := filepath.Join(t.TempDir(), "tool")

	cmd := command(dest, "0755", body)
	cmd.RunAs = "app1"
	if err := fetchFile(context.Background(), cfg, cmd); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dest)
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("the file: %v %v", info, err)
	}
	if got, _ := os.ReadFile(dest); string(got) != body {
		t.Error("the file does not hold what was sent")
	}
	// Written by the helper process: its owner is whoever that process runs as (here the
	// same user; in real use the other account, which is sudo's doing).
	if st, ok := info.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != os.Getuid() {
		t.Errorf("owner = %v", info.Sys())
	}
	if len(partFiles(t, dest)) != 0 {
		t.Error("a .part file was left behind")
	}
}

// A wrong checksum is refused as it always was: by the helper, which checks for itself.
func TestFetchAsAnotherAccountRefusesAFileThatIsNotWhole(t *testing.T) {
	useRealHelper(t)
	_, cfg := fileServer(t, "the PROGRAM")
	dest := filepath.Join(t.TempDir(), "tool")
	write(t, dest, "the old one")

	cmd := command(dest, "0644", "the program") // the checksum of another text
	cmd.RunAs = "app1"
	err := fetchFile(context.Background(), cfg, cmd)
	if err == nil || !strings.Contains(err.Error(), errBadChecksum.Error()) {
		t.Fatalf("error = %v, want the checksum mismatch the helper found", err)
	}
	if got, _ := os.ReadFile(dest); string(got) != "the old one" {
		t.Errorf("the destination holds %q", got)
	}
	if len(partFiles(t, dest)) != 0 {
		t.Error("a .part file was left behind")
	}
}

func TestFetchAsAnAccountNotOnTheListIsRefusedBeforeAnythingIsWritten(t *testing.T) {
	useRealHelper(t)
	body := "x"
	_, cfg := fileServer(t, body)
	dest := filepath.Join(t.TempDir(), "tool")
	for _, name := range []string{"root", "app2", "-u"} {
		cmd := command(dest, "0644", body)
		cmd.RunAs = name
		if err := fetchFile(context.Background(), cfg, cmd); err == nil {
			t.Errorf("as %q: no error", name)
		}
		if exists(dest) {
			t.Errorf("as %q: the file was written", name)
		}
	}
}

// A folder sent as another account is unpacked by the helper.
func TestFetchWithExtractAsAnotherAccount(t *testing.T) {
	useRealHelper(t)
	var buf bytes.Buffer
	if err := writeZip(context.Background(), &buf, makeTree(t)); err != nil {
		t.Fatal(err)
	}
	body := buf.String()
	_, cfg := fileServer(t, body)
	dest := t.TempDir()

	cmd := command(dest, "", body)
	cmd.Extract = true
	cmd.RunAs = "app1"
	if err := fetchFile(context.Background(), cfg, cmd); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dest, "project", "inner", "deeper", "deep.txt")); string(got) != "deep" {
		t.Errorf("the folder was not unpacked: deep.txt = %q", got)
	}
}

// ------------------------------------------------------ the file manager through a real helper

func TestFilesAsAnotherAccountThroughARealHelper(t *testing.T) {
	useRealHelper(t)
	old := filesSupported
	filesSupported = true
	t.Cleanup(func() { filesSupported = old })
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.txt"), "hello")

	reports := &reportLog{}
	conn, _ := serveAsWebSocket(t, func(ctx context.Context, conn *websocket.Conn) {
		runFiles(ctx, conn, json.RawMessage(`{"readonly":false,"run_as":"app1"}`), reports.add)
	})

	list := askFiles(t, conn, request(t, protocol.FileRequest{ID: 1, Op: protocol.OpList, Path: dir}))
	if !list.OK || len(list.Entries) != 1 || list.Entries[0].Name != "a.txt" {
		t.Fatalf("list: %+v", list)
	}
	made := filepath.Join(dir, "made")
	if resp := askFiles(t, conn, request(t, protocol.FileRequest{ID: 2, Op: protocol.OpMkdir, Path: made})); !resp.OK || !exists(made) {
		t.Fatalf("mkdir: %+v", resp)
	}
	if got := reports.all(); len(got) != 1 || got[0].Op != protocol.OpMkdir || got[0].Path != made || !got[0].OK {
		t.Errorf("reports = %+v", got)
	}
	conn.Close(websocket.StatusNormalClosure, "bye")
}
