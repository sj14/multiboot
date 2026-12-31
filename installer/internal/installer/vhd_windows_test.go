//go:build vhdtest && bootassets

package installer

import (
	"os"
	"testing"

	"github.com/sj14/multiboot/installer/internal/disk"
)

func TestWindowsInstall(t *testing.T) {
	path := os.Getenv("MULTIBOOT_TEST_VHD")
	if path == "" {
		t.Fatal("run tests/windows-install.ps1")
	}
	if err := validateAssets(); err != nil {
		t.Fatal(err)
	}
	if d, err := disk.Open(disk.Target{Path: path}, nil); err == nil {
		d.Close()
		t.Fatal("production installer accepted virtual disk")
	}
	update := os.Getenv("MULTIBOOT_TEST_ACTION") == "update"
	d, err := disk.OpenTestVHD(path, update)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := apply(d, update); err != nil {
		t.Fatal(err)
	}
}
