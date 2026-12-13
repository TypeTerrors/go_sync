//go:build !linux && !darwin

package main

import "os/exec"

func detachHost(cmd *exec.Cmd) {}
