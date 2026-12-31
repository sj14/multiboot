package disk

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// From Darwin sys/disk.h. Both supported architectures have 64-bit ints.
const (
	dkGetBlockSize     = 0x40046418
	dkGetBlockCount    = 0x40086419
	dkSynchronizeCache = 0x20006416
)

type device struct {
	*os.File
	medium
}

type scanner func() ([]medium, error)

func (scan scanner) identify(target Target) (medium, error) {
	if !diskPath.MatchString(target.Path) {
		return medium{}, errors.New("expected a whole /dev/diskN USB disk")
	}
	media, err := scan()
	if err != nil {
		return medium{}, err
	}
	return selectMedium(media, target)
}

func selectMedium(media []medium, target Target) (medium, error) {
	for _, m := range media {
		if m.Path != target.Path {
			continue
		}
		if m.Sequence == "" || m.Unavailable != "" {
			return medium{}, errors.New(m.Unavailable)
		}
		if target.Sequence != "" && target.Sequence != m.Sequence {
			return medium{}, errors.New("drive changed; refresh the drive list")
		}
		return m, nil
	}
	return medium{}, errors.New("expected an external removable USB disk")
}

func Open(target Target, confirm func(string) error) (Device, error) {
	return openTarget(target, confirm, scan)
}

func openTarget(target Target, confirm func(string) error, scan scanner) (Device, error) {
	if os.Geteuid() != 0 {
		return nil, errors.New("run as root")
	}
	m, err := scan.identify(target)
	if err != nil {
		return nil, err
	}
	if err := checkSystemDisk(m.Path); err != nil {
		return nil, err
	}
	if target.Sequence == "" {
		fmt.Printf("%s  %.2f GiB  model %q  serial %q\n", m.Path, float64(m.Bytes)/(1<<30), m.Model, m.Serial)
	}
	if confirm != nil {
		if err := confirm(m.Path); err != nil {
			return nil, err
		}
		m, err = scan.identify(m.Target)
		if err != nil {
			return nil, err
		}
	}
	// Never force an unmount. An application with an open file must be
	// able to veto this operation. Recheck identity after Disk Arbitration.
	out, err := exec.Command("/usr/sbin/diskutil", "unmountDisk", m.Path).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("unmounting %s (close open files): %w: %s", m.Path, err, strings.TrimSpace(string(out)))
	}
	m, err = scan.identify(m.Target)
	if err != nil {
		return nil, err
	}
	// IOMediaBSDClient maps O_EXLOCK to exclusive storage access. Opening
	// for writing can remove the partition driver, so retain its extents.
	raw := "/dev/r" + m.Path[len("/dev/"):]
	f, err := os.OpenFile(raw, os.O_RDWR|unix.O_EXLOCK|unix.O_NONBLOCK|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	d := &device{f, m}
	if err := d.verify(scan); err != nil {
		f.Close()
		return nil, err
	}
	return d, nil
}

func (d *device) verify(scan scanner) error {
	current, err := scan.identify(d.Target)
	if err != nil {
		return err
	}
	fd := int(d.Fd())
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return err
	}
	if !current.open || st.Mode&unix.S_IFMT != unix.S_IFCHR || int64(unix.Minor(uint64(st.Rdev))) != d.minor ||
		current.minor != d.minor || current.Bytes != d.Bytes {
		return errors.New("drive changed")
	}
	size, err := unix.IoctlGetInt(fd, dkGetBlockSize)
	if err != nil {
		return err
	}
	count, err := unix.IoctlGetInt(fd, dkGetBlockCount)
	if err != nil {
		return err
	}
	if size != SectorSize || int64(count) != d.Size()/SectorSize {
		return errors.New("unexpected disk geometry")
	}
	return nil
}

func (d *device) Size() int64 { return int64(d.Bytes) }

func (d *device) Sync() error {
	return unix.IoctlSetInt(int(d.Fd()), dkSynchronizeCache, 0)
}

// IOKit reprobes the partition table when the exclusive writer closes.
func (d *device) Refresh() error { return d.Sync() }

func (d *device) CheckPartitions(expected []Extent) error {
	if len(d.parts) != len(expected) {
		return errors.New("expected BIOS, EFI and data partitions")
	}
	for i, want := range expected {
		path := d.Path + "s" + strconv.Itoa(i+1)
		if got, ok := d.parts[path]; !ok || got != want {
			return fmt.Errorf("unexpected partition extent: %s", path)
		}
	}
	return nil
}
