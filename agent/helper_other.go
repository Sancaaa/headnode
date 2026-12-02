//go:build !linux

package agent

func helperShell() error { return errUnsupported }

func helperFilesSetup() {}
