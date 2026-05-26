//go:build windows

// Package setup provides package functionality.
package setup

import (
	"errors"
	"os/exec"
	"syscall"
)

func setProcessGroup(cmd *exec.Cmd) {}

func signalProcessGroup(pid int, sig syscall.Signal) error {
	return errors.New("process groups not supported on windows")
}
