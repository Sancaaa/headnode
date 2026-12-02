//go:build linux

package agent

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"path"
	"strconv"
	"syscall"
)

// helperShell turns this process into the login shell of the account it runs as.
//
// It is exec, not a child process: nothing of ours stays between the shell and the
// terminal, so the account's shell is the only thing there. And the chain is
// agent → sudo → helper → shell, never a shell of the agent's account under the
// terminal: the app could otherwise push keystrokes into that shell (TIOCSTI, R7 of D-73).
func helperShell() error {
	uid := os.Geteuid()
	name, home, shell, err := helperAccount(uid)
	if err != nil {
		return err
	}

	chosen, notice := chooseShell(shell, isExecutable)
	if chosen == "" {
		return errors.New("this account has no usable shell, and neither bash nor sh was found")
	}
	if notice != "" {
		fmt.Fprintln(os.Stderr, notice) // the terminal's own screen
	}

	// A service account's home is often /nonexistent: start at / then.
	dir := "/"
	if info, err := os.Stat(home); err == nil && info.IsDir() {
		dir = home
	}
	if err := os.Chdir(dir); err != nil {
		return fmt.Errorf("go to %s: %w", dir, err)
	}

	_, err = os.Stat("/run/user/" + strconv.Itoa(uid))
	env := helperEnv(name, uid, home, chosen, err == nil, os.Getenv("LANG"))

	// A leading "-" in argv[0] is how a shell is told it is a login shell: it then
	// reads the account's profile files.
	return syscall.Exec(chosen, []string{"-" + path.Base(chosen)}, env)
}

// helperAccount reads the account this process runs as from /etc/passwd, and from the
// system's other sources when it is not in the file (a directory service).
func helperAccount(uid int) (name, home, shell string, err error) {
	if f, openErr := os.Open("/etc/passwd"); openErr == nil {
		name, home, shell, _ = passwdEntry(f, uid)
		f.Close()
	}
	if name == "" {
		account, lookErr := user.LookupId(strconv.Itoa(uid))
		if lookErr != nil {
			return "", "", "", fmt.Errorf("find the account of uid %d: %w", uid, lookErr)
		}
		name, home = account.Username, account.HomeDir
	}
	return name, home, shell, nil
}

// helperFilesSetup makes the file manager start in this account's home folder. sudo's
// environment is its own business (it may or may not set HOME to the target's), and the
// file manager's first request, "home", reads $HOME, so it is set from the account here.
func helperFilesSetup() {
	if _, home, _, err := helperAccount(os.Geteuid()); err == nil && home != "" {
		os.Setenv("HOME", home)
	}
}
