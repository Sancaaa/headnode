//go:build !linux

package agent

import "errors"

// Run as needs sudo and Linux file ownership (D-73). On any other system it stays off,
// and the log says so when `-run-as` was given.
func rootOwnedAndPrivate(path string) error {
	return errors.New("run-as is only supported on Linux")
}

// agentUser is left out of hello on a system that has no run-as.
func agentUser() string { return "" }
