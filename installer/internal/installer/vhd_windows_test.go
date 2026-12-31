//go:build vhdtest && bootassets

package installer

import (
	"os"
	"strings"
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
	action := os.Getenv("MULTIBOOT_TEST_ACTION")
	if action == "busy" {
		d, err := disk.OpenTestVHD(path, true)
		if err == nil {
			d.Close()
			t.Fatal("locked a volume with an open user file")
		}
		if !strings.Contains(err.Error(), "locking ") {
			t.Fatalf("expected a volume lock failure: %v", err)
		}
		return
	}
	update := action == "update"
	t.Log("opening test disk")
	d, err := disk.OpenTestVHD(path, update)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	t.Log("applying", action)
	if err := apply(d, update); err != nil {
		t.Fatal(err)
	}
}
