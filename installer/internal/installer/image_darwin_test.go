//go:build imagetest && bootassets

package installer

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sj14/disktrove/installer/internal/disk"
	"golang.org/x/sys/unix"
)

func TestMacInstall(t *testing.T) {
	path := os.Getenv("DISKTROVE_TEST_DISK")
	image, err := filepath.EvalSymlinks(os.Getenv("DISKTROVE_TEST_IMAGE"))
	if path == "" || err != nil || os.Geteuid() != 0 {
		t.Fatal("run tests/macos-install.sh")
	}
	if err := validateAssets(); err != nil {
		t.Fatal(err)
	}
	drives, err := disk.Drives()
	if err != nil {
		t.Fatal(err)
	}
	for _, drive := range drives {
		if drive.Path == path {
			t.Fatal("production installer listed virtual disk")
		}
	}
	action := os.Getenv("DISKTROVE_TEST_ACTION")
	if action == "busy" {
		d, err := disk.OpenTestImage(path, image, nil)
		if err == nil {
			d.Close()
			t.Fatal("unmounted a busy volume")
		}
		if !strings.Contains(err.Error(), "unmounting ") {
			t.Fatalf("expected unmount refusal: %v", err)
		}
		return
	}
	var confirm func(string) error
	if action == "install" {
		confirm = func(selected string) error {
			if path != selected {
				return errors.New("unexpected test disk")
			}
			return nil
		}
	} else if action != "update" {
		t.Fatal("unknown test operation")
	}
	d, err := disk.OpenTestImage(path, image, confirm)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	raw := "/dev/r" + filepath.Base(path)
	fd, err := unix.Open(raw, unix.O_RDWR|unix.O_EXLOCK|unix.O_NONBLOCK|unix.O_NOFOLLOW, 0)
	if err == nil {
		unix.Close(fd)
		t.Fatal("second exclusive writer was accepted")
	}
	if !errors.Is(err, unix.EBUSY) && !errors.Is(err, unix.EWOULDBLOCK) {
		t.Fatalf("unexpected exclusive open failure: %v", err)
	}
	if action == "install" {
		var sector [disk.SectorSize]byte
		if _, err := d.ReadAt(sector[:], 0); err != nil || !bytes.HasPrefix(sector[:], []byte("disktrove-disposable-image")) {
			t.Fatalf("expected marked disk image: %v", err)
		}
	}
	if err := apply(d, action == "update"); err != nil {
		t.Fatal(err)
	}
}
