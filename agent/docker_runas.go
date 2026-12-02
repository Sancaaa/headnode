package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"headnode/protocol"
)

// A docker session as another account (M13, D-75). The reason it exists: Docker Compose
// reads the stack's compose file, and the files an app account owns are not readable by
// the agent's account, so from the agent's own account "restart this stack" says the file
// is missing. Run as the account that owns them, it is not.
//
// It has the shape of a files session as another account (files_runas.go): the browser
// still talks to the agent, which passes each request as one JSON line to
// `sudo -n -u NAME -- <agent> helper docker`, which answers with one JSON line. The helper
// is the same docker code as the agent's own session (dockerSession), so everything the
// Docker tab does is done as that account, Docker's socket and the `docker compose`
// program included. Unlike files, requests run at the same time (a `stack up` takes
// minutes), so answers come back in any order, matched by id.
//
// The helper is untrusted here as well. The agent decodes and encodes every answer again,
// bounds each line (8 MB), only accepts an answer to a request it is waiting for, checks
// the request itself before passing it on (the same checks the helper makes), and makes
// the docker_change reports itself from the request and the answer.

// helperDockerAnswer is one line of what `helper docker` writes: a DockerResponse, and
// whether it was refused before Docker was asked, because a refusal is not a change that
// was tried and is not reported (D-70).
type helperDockerAnswer struct {
	protocol.DockerResponse
	Refused bool `json:"refused,omitempty"`
}

// serveDockerLines is `helper docker`: requests in, answers out, until the input ends. An
// answer is written as soon as it is ready, so a slow request does not hold up the others,
// and the requests still running when the input ends are finished and answered: closing
// the tab in the middle of a `compose down` must not stop it half way (as in a session
// with no helper). socket is where Docker listens.
func serveDockerLines(ctx context.Context, in io.Reader, out io.Writer, socket string) error {
	session := newDockerSession(socket, nil) // the agent reports: this process has nobody to report to
	requests := bufio.NewScanner(in)
	requests.Buffer(make([]byte, 0, 64*1024), maxHelperLine)

	var writing sync.Mutex // one answer line at a time
	var running sync.WaitGroup
	slots := make(chan struct{}, maxDockerRequests)
	for requests.Scan() {
		line := append([]byte(nil), requests.Bytes()...) // Scan reuses its buffer
		slots <- struct{}{}
		running.Add(1)
		go func() {
			defer func() {
				<-slots
				running.Done()
			}()
			resp, _, err := session.process(ctx, line)
			var refusal *refusedError
			answer, encodeErr := json.Marshal(helperDockerAnswer{DockerResponse: resp, Refused: errors.As(err, &refusal)})
			if encodeErr != nil {
				slog.Warn("could not encode a docker answer", "err", encodeErr)
				return
			}
			writing.Lock()
			defer writing.Unlock()
			out.Write(append(answer, '\n')) // if the agent is gone this fails, and that is fine
		}()
	}
	running.Wait()
	return requests.Err()
}

// dockerShutdownWait is how long the agent waits, after the browser has left, for the
// answers of requests that were still running (so that their changes are still reported).
// A variable only so a test can make it short.
var dockerShutdownWait = composeTimeout + time.Minute

// runDockerAs serves a docker session through `helper docker` of another account.
func runDockerAs(ctx context.Context, conn *websocket.Conn, params protocol.DockerParams, report func(protocol.DockerChange)) error {
	cmd, err := helperCmd(params.RunAs, "docker")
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
	slog.Info("docker session started", "run_as", params.RunAs, "pid", cmd.Process.Pid)
	go logHelperStderr(params.RunAs, stderr)

	err = relayDocker(ctx, conn, stdin, stdout, report)
	finishHelper(cmd, params.RunAs)
	return err
}

// relayDocker is the session loop: requests from the browser to the helper, answers from
// the helper to the browser, and a report for every change that was tried. toHelper is the
// helper's input, which relayDocker closes when the browser leaves, and fromHelper its
// output. It returns nil when the browser leaves, and an error when the helper cannot be
// trusted or has gone, in which case the session is closed with the reason.
func relayDocker(ctx context.Context, conn *websocket.Conn, toHelper io.WriteCloser, fromHelper io.Reader, report func(protocol.DockerChange)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		mu         sync.Mutex
		pending    = map[int64]string{} // request id -> its operation, for what the answer is to be checked against
		closing    atomic.Bool          // the browser left: the helper ending is then expected
		helperErr  error                // why the helper side failed; read only after helperDone is closed
		helperDone = make(chan struct{})
	)
	send := func(resp protocol.DockerResponse) bool {
		reply, err := json.Marshal(resp)
		if err != nil {
			return true // nothing to send, but not the browser's fault
		}
		writeCtx, cancelWrite := context.WithTimeout(ctx, writeTimeout)
		defer cancelWrite()
		return conn.Write(writeCtx, websocket.MessageText, reply) == nil
	}

	// The helper's answers. This goroutine goes on reading after the browser has gone, until
	// the helper is done: a helper that cannot write its last answer would be stuck, and
	// the answer of a change still running is what the audit trail is waiting for.
	go func() {
		defer close(helperDone)
		defer cancel() // the session is over, whichever way: stops the loop below
		fail := func(err error) {
			if !closing.Load() {
				helperErr = err
			}
		}
		answers := bufio.NewScanner(fromHelper)
		answers.Buffer(make([]byte, 0, 64*1024), maxHelperLine)
		browserGone := false
		for answers.Scan() {
			var answer helperDockerAnswer
			if err := json.Unmarshal(answers.Bytes(), &answer); err != nil {
				fail(errors.New("the helper sent something that is not an answer"))
				return
			}
			mu.Lock()
			op, asked := pending[answer.ID]
			delete(pending, answer.ID)
			mu.Unlock()
			if !asked {
				fail(errors.New("the helper answered a request nobody made"))
				return
			}
			resp := answer.DockerResponse // encoded again below: nothing but a DockerResponse gets through
			if report != nil && protocol.IsDockerChange(op) && !answer.Refused {
				// From what was asked and what the answer says, never from the helper's own words
				// about itself: the operation is the one the agent remembered.
				report(protocol.DockerChange{Op: op, Command: resp.Command, OK: resp.OK, Error: truncateUTF8(resp.Error, maxHelperError)})
			}
			if !browserGone && !send(resp) {
				browserGone = true
			}
		}
		if errors.Is(answers.Err(), bufio.ErrTooLong) {
			fail(errors.New("the helper's answer was too big"))
		} else {
			fail(errors.New("the helper ended"))
		}
	}()

	var lostHelper error
	for {
		kind, data, err := conn.Read(ctx)
		if err != nil {
			break // the browser left, the agent is stopping, or the helper side failed
		}
		if kind != websocket.MessageText {
			continue // only text frames carry requests
		}
		var req protocol.DockerRequest
		if err := json.Unmarshal(data, &req); err != nil {
			send(protocol.DockerResponse{Error: "invalid request"})
			continue
		}
		// What the helper would refuse is refused here, so it is never asked. planRequest
		// fills in defaults on what it is given, so it gets a copy: the helper does that
		// itself on the request it receives.
		check := req
		if _, err := planRequest(&check); err != nil {
			send(protocol.DockerResponse{ID: req.ID, Error: err.Error()})
			continue
		}
		mu.Lock()
		_, busy := pending[req.ID]
		if !busy {
			pending[req.ID] = req.Op
		}
		mu.Unlock()
		if busy {
			send(protocol.DockerResponse{ID: req.ID, Error: "that request id is already in use"})
			continue
		}
		// Encoded again, never passed on as the browser sent it: a line break inside the
		// frame would be a second request.
		line, err := json.Marshal(req)
		if err != nil {
			return err
		}
		if _, err := toHelper.Write(append(line, '\n')); err != nil {
			lostHelper = fmt.Errorf("the helper is gone: %w", err)
			break
		}
	}

	// Closing its input is what tells the helper the session is over. It finishes what it
	// is doing first, and the answers are still read, reported and (if the browser is
	// still there, which it is not unless the helper failed) sent.
	closing.Store(true)
	toHelper.Close()
	select {
	case <-helperDone:
	case <-time.After(dockerShutdownWait):
		slog.Warn("a docker helper did not finish after the browser left")
	}

	// Safe to read: helperDone is closed, or the helper failed before closing was set.
	if lostHelper != nil {
		conn.Close(websocket.StatusInternalError, closeReason(lostHelper.Error()))
		return lostHelper
	}
	select {
	case <-helperDone:
		if helperErr != nil {
			conn.Close(websocket.StatusInternalError, closeReason(helperErr.Error()))
			return helperErr
		}
	default:
	}
	return nil
}
