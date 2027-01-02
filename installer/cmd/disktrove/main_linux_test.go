package main

import (
	"strings"
	"testing"
)

func TestHeadlessCommands(t *testing.T) {
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("HOME", "/proc/no-cache")
	t.Setenv("XDG_CACHE_HOME", "/proc/no-cache")
	for _, args := range [][]string{nil, {"--help"}, {"--version"}} {
		if err := run(args); err != nil {
			t.Errorf("%v: %v", args, err)
		}
	}
	if err := run([]string{"gui"}); err == nil {
		t.Fatal("started GUI without a display")
	}
	if strings.Contains(usage(), "disktrove gui") != withGUI {
		t.Fatal("help does not match build")
	}
}
