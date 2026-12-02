//go:build linux

package agent

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"syscall"
)

// rootOwnedAndPrivate says whether a file or folder belongs to root and cannot be
// changed by its group or by others. See setupRunAs for why that matters.
func rootOwnedAndPrivate(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("cannot read who owns it")
	}
	if st.Uid != 0 {
		return fmt.Errorf("it is owned by uid %d, not by root", st.Uid)
	}
	if info.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("its mode %o lets its group or others write to it", info.Mode().Perm())
	}
	return nil
}

// agentUser is the name of the account the agent runs as, for hello.
func agentUser() string {
	account, err := user.Current()
	if err != nil {
		return ""
	}
	return account.Username
}
