package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strconv"
	"strings"
)

// The helper is this same program started by sudo as an app account, for one session
// (M13, D-73): `headnode-agent helper <what>`. It is not a second program, so there is
// nothing more to install, and the sudoers rule names only this file.
//
// The helper never reads agent.json (it could not: the file belongs to the agent's
// account) and never gets the agent's secret. Everything it needs is in its arguments
// and in its own account.

// RunHelper is the `helper` command. It returns only on an error: `shell` replaces the
// process with the login shell.
func RunHelper(args []string) error {
	if len(args) == 0 {
		return errors.New("helper needs a command: ping, shell, files, download, docker or put")
	}
	// The sudoers rule never names root, and the installer and the agent refuse it. This
	// is the last of those checks and costs nothing: a helper that finds itself running
	// as root is a mistake somewhere.
	if os.Geteuid() == 0 {
		return errors.New("the helper never runs as root")
	}
	switch args[0] {
	case "ping":
		// The agent's probe: proof that sudo lets this account run the helper.
		fmt.Println("ok")
		return nil
	case "shell":
		return helperShell()
	case "files":
		// `files` or `files -readonly`. The agent refuses changes itself in a read-only
		// session before it forwards anything; this flag is the second lock on the door.
		readOnly := false
		for _, arg := range args[1:] {
			if arg != "-readonly" {
				return fmt.Errorf("unknown option %q", arg)
			}
			readOnly = true
		}
		helperFilesSetup()
		return serveFileLines(os.Stdin, os.Stdout, readOnly)
	case "download":
		// `download PATH`: the first line of the output says what follows (see serveDownload).
		if len(args) != 2 {
			return errors.New("download needs one path")
		}
		helperFilesSetup()
		return serveDownload(context.Background(), args[1], os.Stdout)
	case "docker":
		// The Docker tab's requests as JSON lines, answered as JSON lines (D-75). HOME is set
		// from the account, because `docker compose` reads its configuration from there.
		helperFilesSetup()
		return serveDockerLines(context.Background(), os.Stdin, os.Stdout, dockerSocket)
	case "put":
		// The file arrives on standard input; a failure is one line on standard error.
		if err := servePut(args[1:], os.Stdin); err != nil {
			return errors.New(describe(err))
		}
		return nil
	default:
		return fmt.Errorf("unknown helper command %q", args[0])
	}
}

// defaultPath is what a login on Debian starts with. /etc/profile of the account's own
// shell usually sets it again, so this only matters for a shell that reads nothing.
const defaultPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

// passwdEntry finds the account with this uid in the text of /etc/passwd
// (name:password:uid:gid:comment:home:shell). ok is false when there is no such line.
func passwdEntry(passwd io.Reader, uid int) (name, home, shell string, ok bool) {
	scanner := bufio.NewScanner(passwd)
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), ":")
		if len(fields) < 7 {
			continue
		}
		if n, err := strconv.Atoi(fields[2]); err == nil && n == uid {
			return fields[0], fields[5], fields[6], true
		}
	}
	return "", "", "", false
}

// chooseShell returns the shell to start. A service account's shell is often
// /usr/sbin/nologin or /bin/false, which would end the session at once. `sudo -u` does
// not care what the shell is, and refusing would push an admin to run
// `usermod -s /bin/bash`, which opens `su` and SSH for everyone (D-73). So such an
// account gets bash, and notice says so, to be shown in the terminal.
func chooseShell(shell string, usable func(string) bool) (chosen, notice string) {
	switch path.Base(shell) {
	case "nologin", "false", ".", "/":
		// not a login shell: fall through to the fallback below
	default:
		if path.IsAbs(shell) && usable(shell) {
			return shell, ""
		}
	}
	chosen = pickShell([]string{"/bin/bash", "/usr/bin/bash", "/bin/sh"}, usable)
	if chosen == "" {
		return "", ""
	}
	was := shell
	if was == "" {
		was = "(none)"
	}
	return chosen, "headnode: the shell of this account is " + was + ", so " + chosen + " is used instead."
}

// helperEnv is the environment of the login shell. Everything comes from the account, not
// from the caller, because sudo clears the caller's environment anyway.
func helperEnv(name string, uid int, home, shell string, hasRuntimeDir bool, lang string) []string {
	env := []string{
		"HOME=" + home,
		"USER=" + name,
		"LOGNAME=" + name,
		"SHELL=" + shell,
		"PATH=" + defaultPath,
		"TERM=xterm-256color", // what xterm.js speaks, the only client there is
	}
	// An app that runs as `systemctl --user` needs this to find its manager: without
	// it `systemctl --user` says it cannot connect to the bus.
	if hasRuntimeDir {
		env = append(env, "XDG_RUNTIME_DIR=/run/user/"+strconv.Itoa(uid))
	}
	if lang != "" {
		env = append(env, "LANG="+lang)
	}
	return env
}

// maxHelperLine bounds one line of the helper's protocol, both the requests it reads
// and the answers the agent reads from it (D-73). It is the biggest thing one request
// can honestly be: a saved file is at most protocol.MaxEditBytes of text, which is
// several times bigger once escaped, and a directory listing is capped too.
const maxHelperLine = 8 << 20

// serveFileLines is `helper files`: the file manager's requests as one JSON line each on
// in, and one answer line each on out, until in ends. It is the same code as a files
// session (handleFileRequest and so doFileOp), only the transport differs, so there is
// no second copy of the file logic to keep right.
//
// It reports nothing to the server: the helper has no connection to it, and an account
// that may be compromised must not be the one who writes the audit trail (D-73). The
// agent, which sees both the request and the answer, does that.
//
// The secret-file guard (D-62) is not applied here, and does not need to be: the helper
// never learns where agent.json is, and the account it runs as cannot open the agent's
// private folder anyway, which is the stronger protection.
func serveFileLines(in io.Reader, out io.Writer, readOnly bool) error {
	requests := bufio.NewScanner(in)
	requests.Buffer(make([]byte, 0, 64*1024), maxHelperLine)
	for requests.Scan() {
		answer, err := json.Marshal(handleFileRequest(requests.Bytes(), readOnly, nil))
		if err != nil {
			return err
		}
		// One write, newline included: the line is never seen half sent.
		if _, err := out.Write(append(answer, '\n')); err != nil {
			return err
		}
	}
	return requests.Err() // nil when the agent closed our input: the session is over
}
