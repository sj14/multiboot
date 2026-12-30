package main

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/sj14/multiboot/installer/internal/disk"
)

// The Nix build supplies an immutable, absolute path to the matching helper.
var helper string

func runHelper(target disk.Target, action, confirmation string) error {
	if helper == "" {
		return errors.New("Build the GUI with Nix to enable disk operations.")
	}
	cmd := exec.Command("pkexec", helper, action, target.Path, target.Sequence, confirmation)
	output, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 126 {
		return errors.New("Authorization cancelled.")
	}
	if msg := strings.TrimSpace(string(output)); msg != "" {
		return errors.New(msg)
	}
	return fmt.Errorf("starting privileged installer: %w", err)
}
