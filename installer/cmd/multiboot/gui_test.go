//go:build gui

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sj14/multiboot/installer/internal/disk"
	ui "go.hasen.dev/shirei"
)

func TestShireiScreens(t *testing.T) {
	dir := os.Getenv("MULTIBOOT_SNAPSHOTS")
	if dir == "" {
		dir = t.TempDir()
	}
	var win window
	snapshot := func(name string) {
		t.Helper()
		if err := ui.RenderToPNG(filepath.Join(dir, name+".png"), 540, 352, win.frame); err != nil {
			t.Fatal(err)
		}
	}
	win.setDrives(nil)
	snapshot("empty")
	devices := []disk.Drive{{
		Target: disk.Target{Path: "/dev/sdx", Sequence: "42"},
		Model:  "Example USB", Serial: "USB-0024", Bytes: 32 << 30,
	}}
	win.setDrives(devices)
	win.selected = 0
	win.status = "Back up your files before proceeding."
	snapshot("selected")
	win.action = "install"
	snapshot("install")
	win.action = "update"
	snapshot("update")
	win.action = ""
	win.setDrives(devices)
	if win.selected != -1 {
		t.Fatal("refresh must clear the previous selection")
	}
}
