//go:build linux || darwin

package main

import (
	"os/exec"
	"syscall"
)

func detachHost(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
