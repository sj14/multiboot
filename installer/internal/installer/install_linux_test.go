package installer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAssets(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BIOS", dir)
	t.Setenv("EFI", filepath.Join(dir, "BOOTX64.EFI"))
	for _, name := range []string{"BOOTX64.EFI", "BIOS.TAR", "core.img", "mbr.bin"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte{1}, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		mbr, core int64
		valid     bool
	}{
		{440, 2 << 20, true},
		{439, 1, false},
		{441, 1, false},
		{440, 0, false},
		{440, (2 << 20) + 1, false},
	} {
		if err := os.Truncate(filepath.Join(dir, "mbr.bin"), tc.mbr); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(filepath.Join(dir, "core.img"), tc.core); err != nil {
			t.Fatal(err)
		}
		_, err := loadAssets()
		if (err == nil) != tc.valid {
			t.Errorf("MBR %d, core %d: valid=%t, err=%v", tc.mbr, tc.core, tc.valid, err)
		}
	}
}
