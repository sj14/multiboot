package installer

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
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

func List() error {
	return run("lsblk", "-o", "PATH,MODEL,SIZE,SERIAL,TRAN,RM,RO,MOUNTPOINTS")
}

type disk struct {
	path, identity string
}

var diskPath = regexp.MustCompile(`^/dev/sd[a-z]+$`)
var diskID = regexp.MustCompile(`^[0-9]+:[0-9]+ [0-9]+$`)

func identify(path string) (disk, error) {
	info, err := os.Lstat(path)
	if !diskPath.MatchString(path) || err != nil || info.Mode().Type() != os.ModeDevice {
		return disk{}, errors.New("expected a whole /dev/sdX block device")
	}
	id, err := output("lsblk", "-dnro", "MAJ:MIN,DISK-SEQ", path)
	if err != nil {
		return disk{}, err
	}
	if !diskID.MatchString(id) {
		return disk{}, errors.New("cannot identify disk reliably")
	}
	d := disk{path, id}
	if err := d.check(); err != nil {
		return disk{}, err
	}
	return d, run("lsblk", "-d", "-o", "PATH,MODEL,SIZE,SERIAL", path)
}

func (d disk) check() error {
	if err := expect(d.identity, "lsblk", "-dnro", "MAJ:MIN,DISK-SEQ", d.path); err != nil {
		return fmt.Errorf("drive changed: %w", err)
	}
	if err := expect("disk usb 1 0", "lsblk", "-dnro", "TYPE,TRAN,RM,RO", d.path); err != nil {
		return fmt.Errorf("expected writable removable USB storage: %w", err)
	}
	size, err := output("lsblk", "-bdnro", "SIZE", d.path)
	if err != nil {
		return err
	}
	bytes, err := strconv.ParseUint(size, 10, 64)
	if err != nil || bytes < 1<<30 {
		return errors.New("minimum size: 1 GiB")
	}
	if err := expect("512", "blockdev", "--getss", d.path); err != nil {
		return fmt.Errorf("BIOS boot requires 512-byte logical sectors: %w", err)
	}
	devices, err := output("lsblk", "-nrpo", "NAME,TYPE,MOUNTPOINTS", d.path)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(devices, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || (fields[1] != "disk" && fields[1] != "part") {
			return fmt.Errorf("mounted or in use: %s", line)
		}
		holders, err := os.ReadDir(filepath.Join("/sys/class/block", filepath.Base(fields[0]), "holders"))
		if err != nil {
			return err
		}
		if len(holders) != 0 {
			return fmt.Errorf("active holders: %s", fields[0])
		}
	}
	return nil
}
