//go:build unix

package main

import (
	"os/exec"
	"syscall"
)

// detach gives the shell its own session, so that an interactive one cannot
// take over the terminal this program runs in.
func detach(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
