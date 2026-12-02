package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"

	"headnode/protocol"
)

// A files session as another account (M13 Part 2, D-73). The browser still talks to the
// agent over the session's WebSocket, but every request is passed on to
// `sudo -n -u NAME -- <agent> helper files`, which answers it as that account: one JSON
// line in, one JSON line out. So the account's own permissions decide what can be read
// and written, and what is created belongs to it.
//
// The helper's answers are untrusted. The account may belong to an app that has been
// broken into, and with ptrace_scope=0 it could rewrite what its own helper says. So the
// agent never forwards a line as it is: it decodes the answer into a FileResponse and
// encodes it again, bounds its size, insists that the id is the one it asked about, and
// makes the file_change report (the audit trail) itself, from the request and from
// whether the answer says it worked. The helper cannot write to the audit log at all.

// runFilesAs serves a files session through the helper of the account in params.RunAs.
func runFilesAs(ctx context.Context, conn *websocket.Conn, params protocol.FilesParams, report func(protocol.FileChange)) error {
	args := []string{"files"}
	if params.ReadOnly {
		args = append(args, "-readonly") // the agent refuses changes first: this is the second lock
	}
	cmd, err := helperCmd(params.RunAs, args...)
	if err != nil {
		conn.Close(websocket.StatusPolicyViolation, closeReason(err.Error()))
		return err
	}
	stdin, err1 := cmd.StdinPipe()
	stdout, err2 := cmd.StdoutPipe()
	stderr, err3 := cmd.StderrPipe()
	if err := errors.Join(err1, err2, err3); err != nil {
		conn.Close(websocket.StatusInternalError, "cannot start the helper")
		return fmt.Errorf("pipes of the helper: %w", err)
	}
	if err := cmd.Start(); err != nil {
		conn.Close(websocket.StatusInternalError, closeReason("cannot start the helper: "+err.Error()))
		return fmt.Errorf("start the helper: %w", err)
	}
	slog.Info("file session started", "readonly", params.ReadOnly, "run_as", params.RunAs, "pid", cmd.Process.Pid)
	go logHelperStderr(params.RunAs, stderr)

	err = relayFiles(ctx, conn, params.ReadOnly, stdin, stdout, report)

	// The helper ends by itself when its input closes. If it does not (it is stuck in a
	// read from a dead network disk, say) the agent can only signal sudo, not the other
	// account's process: that is the limit D-73 describes, and restarting the unit, which
	// kills its whole cgroup, is the way out.
	stdin.Close()
	finishHelper(cmd, params.RunAs)
	return err
}

// waitUntil reports whether done was closed within the time.
func waitUntil(done <-chan struct{}, d time.Duration) bool {
	select {
	case <-done:
		return true
	case <-time.After(d):
		return false
	}
}

// logHelperStderr writes what the helper printed on its error output to the log, a few
// lines at most: it comes from another account, and must not be able to fill the journal.
func logHelperStderr(account string, r io.Reader) {
	text, _ := io.ReadAll(io.LimitReader(r, 4096))
	io.Copy(io.Discard, r) // go on reading, or the helper would block on a full pipe
	if text := strings.TrimSpace(string(text)); text != "" {
		slog.Warn("the helper wrote on its error output", "run_as", account, "text", text)
	}
}

// relayFiles is the session loop: a request from the browser, passed to the helper, its
// answer back. toHelper and fromHelper are the helper's input and output. It returns nil
// when the browser leaves, and an error when the helper cannot be trusted any more, in
// which case the session ends with the reason.
func relayFiles(ctx context.Context, conn *websocket.Conn, readOnly bool, toHelper io.Writer, fromHelper io.Reader, report func(protocol.FileChange)) error {
	// A save carries a whole small file as JSON text, as in a session with no helper.
	conn.SetReadLimit(4 << 20)
	answers := bufio.NewScanner(fromHelper)
	answers.Buffer(make([]byte, 0, 64*1024), maxHelperLine)

	for {
		kind, data, err := conn.Read(ctx)
		if err != nil {
			return nil // the browser left, or the agent is stopping: a normal end
		}
		if kind != websocket.MessageText {
			continue // only text frames carry requests
		}
		resp, err := askHelper(data, readOnly, toHelper, answers, report)
		if err != nil {
			conn.Close(websocket.StatusInternalError, closeReason(err.Error()))
			return err
		}
		reply, err := json.Marshal(resp)
		if err != nil {
			return err
		}
		writeCtx, cancel := context.WithTimeout(ctx, writeTimeout)
		err = conn.Write(writeCtx, websocket.MessageText, reply)
		cancel()
		if err != nil {
			return nil
		}
	}
}

// maxHelperError is how much of an error message from the helper is kept. The helper's
// own errors are a few words; more is an account making things up.
const maxHelperError = 300

// askHelper handles one request. A problem with the request itself is an ordinary
// failed answer, like in a session with no helper. An error return means the helper
// misbehaved and the session cannot go on.
func askHelper(data []byte, readOnly bool, toHelper io.Writer, answers *bufio.Scanner, report func(protocol.FileChange)) (protocol.FileResponse, error) {
	var req protocol.FileRequest
	if err := json.Unmarshal(data, &req); err != nil {
		return protocol.FileResponse{Error: "invalid request"}, nil
	}
	// Whatever the helper would say, these never reach it: an operation we do not know,
	// and a change in a read-only session. The helper is told read-only as well, but a
	// role is enforced here, in the process that belongs to the agent's own account.
	if !isFileOp(req.Op) {
		return protocol.FileResponse{ID: req.ID, Error: errUnknownOp.Error()}, nil
	}
	if readOnly && isFileChange(req.Op) {
		reportChange(report, req, errReadOnly) // reports nothing: nothing was attempted
		return protocol.FileResponse{ID: req.ID, Error: errReadOnly.Error()}, nil
	}

	// The request is encoded again, never passed on as the browser sent it: a frame may
	// hold line breaks between its tokens, and a line break would be a second request.
	line, err := json.Marshal(req)
	if err != nil {
		return protocol.FileResponse{}, err
	}
	if _, err := toHelper.Write(append(line, '\n')); err != nil {
		return protocol.FileResponse{}, fmt.Errorf("the helper is gone: %w", err)
	}

	if !answers.Scan() {
		switch err := answers.Err(); {
		case errors.Is(err, bufio.ErrTooLong):
			return protocol.FileResponse{}, errors.New("the helper's answer was too big")
		case err != nil:
			return protocol.FileResponse{}, fmt.Errorf("the helper is gone: %w", err)
		}
		return protocol.FileResponse{}, errors.New("the helper ended")
	}
	var resp protocol.FileResponse
	if err := json.Unmarshal(answers.Bytes(), &resp); err != nil {
		return protocol.FileResponse{}, errors.New("the helper sent something that is not an answer")
	}
	if resp.ID != req.ID {
		return protocol.FileResponse{}, errors.New("the helper answered another request")
	}
	resp.Error = truncateUTF8(resp.Error, maxHelperError)

	// The audit report is the agent's, from what was asked and whether it worked.
	var failed error
	if !resp.OK {
		failed = errors.New(resp.Error)
		if resp.Error == "" {
			failed = errors.New("the operation failed")
			resp.Error = failed.Error()
		}
	}
	reportChange(report, req, failed)
	return resp, nil
}

// isFileOp says whether op is one a files session knows.
func isFileOp(op string) bool {
	switch op {
	case protocol.OpHome, protocol.OpList, protocol.OpStat, protocol.OpProps, protocol.OpRead:
		return true
	}
	return isFileChange(op)
}

// isFileChange says whether op changes something on the disk: what a read-only session
// refuses, and what is reported to the server.
func isFileChange(op string) bool {
	switch op {
	case protocol.OpMkdir, protocol.OpRename, protocol.OpDelete, protocol.OpCopy, protocol.OpChmod, protocol.OpWrite:
		return true
	}
	return false
}

// truncateUTF8 cuts s to at most n bytes without cutting a character in half.
func truncateUTF8(s string, n int) string {
	for len(s) > n {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}
	return s
}
