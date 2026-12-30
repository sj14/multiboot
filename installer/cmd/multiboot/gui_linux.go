//go:build gui

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/sj14/multiboot/installer/internal/disk"
)

// The Nix build supplies paths for the dependencies of Tk's embedded libraries.
// The dynamic loader reads LD_LIBRARY_PATH at process startup.
var tkLibs string

func prepareGUI() error {
	path := os.Getenv("LD_LIBRARY_PATH")
	if tkLibs == "" || path == tkLibs || strings.HasPrefix(path, tkLibs+":") {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	libs := tkLibs
	if path != "" {
		libs += ":" + path
	}
	if err := os.Setenv("LD_LIBRARY_PATH", libs); err != nil {
		return err
	}
	return syscall.Exec(exe, os.Args, os.Environ())
}

// pkexec will reopen this path as root. Reject binaries or parent directories
// that an unprivileged user can replace while authorization is pending.
func trustedExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	for path := exe; ; path = filepath.Dir(path) {
		info, err := os.Lstat(path)
		if err != nil {
			return "", err
		}
		// A sticky directory such as /nix/store protects its root-owned children.
		protected := info.IsDir() && info.Mode()&os.ModeSticky != 0
		if info.Sys().(*syscall.Stat_t).Uid != 0 || info.Mode()&os.ModeSymlink != 0 || (!protected && info.Mode().Perm()&0022 != 0) {
			return "", fmt.Errorf("unsafe path for authorization: %s; use the Nix build or a root-owned installation", path)
		}
		if path == "/" {
			return exe, nil
		}
	}
}

func runHelper(target disk.Target, action, confirmation string) error {
	exe, err := trustedExecutable()
	if err != nil {
		return err
	}
	cmd := exec.Command("pkexec", exe, "internal-apply", action, target.Path, target.Sequence, confirmation)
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
