package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/coder/websocket"

	"headnode/protocol"
)

// Download and file send as another account (M13 Part 3, D-73). Both reuse the code of
// an ordinary download and an ordinary fetch, with the helper as the account in the
// middle: for a download the helper READS as the account and the agent passes the bytes
// on, for a send the agent DOWNLOADS (it alone holds the credentials, and the helper
// never gets them) and the helper WRITES as the account, so what it makes belongs to it.

// ------------------------------------------------------------------ the helper side

// helperDownloadHead is the one line a `helper download` starts with. Either the file is
// there (Name and Size, like protocol.DownloadHeader) and its bytes follow until the
// end of the output, or Error says why not and nothing follows.
type helperDownloadHead struct {
	Name  string `json:"name,omitempty"`
	Size  int64  `json:"size"`
	Error string `json:"error,omitempty"`
}

// serveDownload is `helper download PATH`: the same prepareDownload and writers as a
// download in the agent's own account, with standard output where the WebSocket was. A
// file that cannot be opened is an answer (the first line says so), not a crash.
func serveDownload(ctx context.Context, p string, out io.Writer) error {
	d, err := prepareDownload(p)
	if err != nil {
		return writeHelperHead(out, helperDownloadHead{Error: describe(err)})
	}
	defer d.close()
	if err := writeHelperHead(out, helperDownloadHead{Name: d.name, Size: d.size}); err != nil {
		return err
	}
	return d.write(ctx, out)
}

func writeHelperHead(out io.Writer, head helperDownloadHead) error {
	line, err := json.Marshal(head)
	if err != nil {
		return err
	}
	_, err = out.Write(append(line, '\n'))
	return err
}

// servePut is `helper put -dest PATH -mode 0644 -sha256 HEX -size N [-extract]`: the
// body of the file arrives on in, and saveVerified, the same code that saves a file in
// the agent's own account, writes it as this one. Everything is checked again here: the
// helper trusts nobody, not even the agent.
func servePut(args []string, in io.Reader) error {
	flags := flag.NewFlagSet("put", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var cmd protocol.Fetch
	flags.StringVar(&cmd.DestPath, "dest", "", "")
	flags.StringVar(&cmd.Mode, "mode", "", "")
	flags.StringVar(&cmd.SHA256, "sha256", "", "")
	flags.Int64Var(&cmd.Size, "size", 0, "")
	flags.BoolVar(&cmd.Extract, "extract", false, "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return errors.New("bad arguments for put")
	}
	dest, mode, err := checkFetch(cmd)
	if err != nil {
		return err
	}
	return saveVerified(in, dest, mode, cmd)
}

// ------------------------------------------------------------------ the agent's side

// runDownloadAs serves a download session through `helper download` of another account.
func runDownloadAs(ctx context.Context, conn *websocket.Conn, params protocol.DownloadParams) error {
	// An absolute path always starts with a slash, so it can never be read as an option.
	abs, err := absPath(params.Path)
	if err != nil {
		conn.Close(websocket.StatusInternalError, closeReason(describe(err)))
		return err
	}
	cmd, err := helperCmd(params.RunAs, "download", abs)
	if err != nil {
		conn.Close(websocket.StatusPolicyViolation, closeReason(err.Error()))
		return err
	}
	stderr := &boundedBuffer{max: 4096}
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		conn.Close(websocket.StatusInternalError, "cannot start the helper")
		return err
	}
	if err := cmd.Start(); err != nil {
		conn.Close(websocket.StatusInternalError, closeReason("cannot start the helper: "+err.Error()))
		return fmt.Errorf("start the helper: %w", err)
	}
	slog.Info("download as another account", "run_as", params.RunAs, "pid", cmd.Process.Pid)
	defer finishHelper(cmd, params.RunAs)

	// The first line, bounded by the buffer: the header, or why there is none.
	// What the helper writes is untrusted (D-73), so it is checked before it is used.
	reader := bufio.NewReaderSize(stdout, downloadChunk)
	line, err := reader.ReadSlice('\n')
	if err != nil {
		conn.Close(websocket.StatusInternalError, closeReason("read error: the helper sent no header"))
		return fmt.Errorf("read the helper's header: %w", err)
	}
	var head helperDownloadHead
	if err := json.Unmarshal(line, &head); err != nil {
		conn.Close(websocket.StatusInternalError, closeReason("read error: the helper sent a bad header"))
		return errors.New("the helper's header is not JSON")
	}
	if head.Error != "" {
		conn.Close(websocket.StatusInternalError, closeReason(plainText(head.Error, maxHelperError)))
		return errors.New(plainText(head.Error, maxHelperError))
	}
	if !plainFileName(head.Name) || head.Size < -1 {
		conn.Close(websocket.StatusInternalError, closeReason("read error: the helper sent a bad header"))
		return errors.New("the helper's header has a bad name or size")
	}

	ctx = conn.CloseRead(ctx)
	header, err := json.Marshal(protocol.DownloadHeader{Name: head.Name, Size: head.Size})
	if err != nil {
		return err
	}
	if err := conn.Write(ctx, websocket.MessageText, header); err != nil {
		return nil
	}

	var sent int64
	buf := make([]byte, downloadChunk)
	for {
		n, readErr := reader.Read(buf)
		if n > 0 {
			sent += int64(n)
			if head.Size >= 0 && sent > head.Size {
				conn.Close(websocket.StatusInternalError, closeReason("read error: the file changed while it was read"))
				return errors.New("the helper sent more than its header said")
			}
			if err := conn.Write(ctx, websocket.MessageBinary, buf[:n]); err != nil {
				return nil // the other side is gone: finishHelper ends the helper
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			conn.Close(websocket.StatusInternalError, closeReason("read error: "+describe(readErr)))
			return readErr
		}
	}

	// The helper exits non-zero when it could not finish: that is the difference between
	// a whole file and one that stopped, which a normal close would hide.
	if err := cmd.Wait(); err != nil {
		reason := "read error: " + helperFailure(stderr)
		conn.Close(websocket.StatusInternalError, closeReason(reason))
		return errors.New(reason)
	}
	if head.Size >= 0 && sent != head.Size {
		conn.Close(websocket.StatusInternalError, closeReason("read error: the file changed while it was read"))
		return errors.New("the helper sent less than its header said")
	}
	conn.Close(websocket.StatusNormalClosure, "")
	return nil
}

// saveAsAccount puts a file the agent has downloaded where the helper of another account
// writes it. body is the HTTP body, read here by the agent: the helper only ever sees
// bytes on its input and its arguments, never the agent's credentials.
func saveAsAccount(body io.Reader, cmd protocol.Fetch) error {
	args := []string{"put", "-dest", cmd.DestPath, "-mode", cmd.Mode, "-sha256", cmd.SHA256,
		"-size", strconv.FormatInt(cmd.Size, 10)}
	if cmd.Extract {
		args = append(args, "-extract")
	}
	helper, err := helperCmd(cmd.RunAs, args...)
	if err != nil {
		return err
	}
	stderr := &boundedBuffer{max: 4096}
	helper.Stderr = stderr
	stdin, err := helper.StdinPipe()
	if err != nil {
		return err
	}
	if err := helper.Start(); err != nil {
		return fmt.Errorf("start the helper: %w", err)
	}

	copied := make(chan error, 1)
	go func() {
		_, err := io.Copy(stdin, body)
		stdin.Close() // the end of the input is the end of the file
		copied <- err
	}()
	waitErr := helper.Wait()
	if waitErr == nil {
		return nil // the helper checked size and checksum itself, and renamed the file into place
	}

	// It failed. If the download broke off, say that rather than what the helper made of
	// the short file. The goroutine is given a moment: it may be stuck on a stalled
	// network read, and the caller closing the body ends that.
	select {
	case err := <-copied:
		if err != nil && !isBrokenPipe(err) {
			return fmt.Errorf("download: %w", err)
		}
	case <-time.After(time.Second):
	}
	return errors.New(helperFailure(stderr))
}

// finishHelper makes sure a helper that is no longer wanted ends. It ends by itself when
// its input closes or its output is no longer read, and the agent cannot signal another
// account's process (D-73), so after a short wait it signals sudo, which is all it can.
func finishHelper(cmd *exec.Cmd, account string) {
	exited := make(chan struct{})
	go func() {
		cmd.Wait() // a second Wait after the first has returned is harmless: it only reports an error
		close(exited)
	}()
	if waitUntil(exited, 2*time.Second) {
		return
	}
	slog.Warn("the helper did not end, killing sudo", "run_as", account)
	cmd.Process.Kill()
	waitUntil(exited, 5*time.Second)
}

// helperFailure is the short reason the helper gave on its error output, without the
// "helper: " every message of the helper starts with.
func helperFailure(stderr *boundedBuffer) string {
	text := strings.TrimSpace(stderr.String())
	if line, _, found := strings.Cut(text, "\n"); found {
		text = line
	}
	text = strings.TrimPrefix(text, "helper: ")
	if text = plainText(text, maxHelperError); text != "" {
		return text
	}
	return "the helper failed"
}

// plainText cuts s to n bytes and removes control characters: it comes from another
// account and ends up in a log, a close reason and a page.
func plainText(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	return truncateUTF8(s, n)
}

// plainFileName says whether name is something a download can be called: one name, not
// a path, and nothing the browser could be confused by.
func plainFileName(name string) bool {
	return name != "" && len(name) <= 255 && name != "." && name != ".." &&
		!strings.ContainsAny(name, "/\\\x00") && plainText(name, 255) == name
}

func isBrokenPipe(err error) bool {
	return errors.Is(err, io.ErrClosedPipe) || strings.Contains(err.Error(), "broken pipe") ||
		strings.Contains(err.Error(), "file already closed")
}

// boundedBuffer keeps the first max bytes written to it and drops the rest, so that what
// a helper prints on its error output can never grow without bound.
type boundedBuffer struct {
	buf bytes.Buffer
	max int
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if room := b.max - b.buf.Len(); room > 0 {
		b.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func (b *boundedBuffer) String() string { return b.buf.String() }
