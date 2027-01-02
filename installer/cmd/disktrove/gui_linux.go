//go:build gui

package main

import "os/exec"

func privilegedCommand(args ...string) *exec.Cmd {
	return exec.Command("pkexec", args...)
}
