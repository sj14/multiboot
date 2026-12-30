package installer

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %v: %w", name, args, err)
	}
	return nil
}

func output(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s %v: %w", name, args, err)
	}
	return strings.TrimRight(string(out), "\n"), nil
}

func expect(want, name string, args ...string) error {
	got, err := output(name, args...)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("%s %v: expected %q, got %q", name, args, want, got)
	}
	return nil
}
