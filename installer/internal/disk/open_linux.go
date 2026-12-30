package disk

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

type device struct {
	*os.File
	disk disk
	size int64
}

func (d *device) Size() int64 { return d.size }

func Open(target Target, confirm func(string) error) (Device, error) {
	if os.Geteuid() != 0 {
		return nil, errors.New("run as root")
	}
	path := target.Path
	d, err := identify(path)
	if err != nil {
		return nil, err
	}
	if target.Sequence != "" && d.sequence != target.Sequence {
		return nil, errors.New("drive changed; refresh the drive list")
	}
	if target.Sequence == "" {
		if err := printDisks([]string{filepath.Base(path)}, nil); err != nil {
			return nil, err
		}
	}
	if confirm != nil {
		if err := confirm(path); err != nil {
			return nil, err
		}
	}
	// Hold a single exclusive descriptor throughout. No partition device
	// nodes are reopened after confirmation, even after repartitioning.
	f, err := os.OpenFile(path, os.O_RDWR|syscall.O_EXCL|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	success := false
	defer func() {
		if !success {
			f.Close()
		}
	}()
	// udev may briefly hold a shared lock after another writer closes.
	// Keep the same exclusive descriptor and recheck identity after locking.
	deadline := time.Now().Add(2 * time.Second)
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if err != syscall.EWOULDBLOCK || time.Now().After(deadline) {
			return nil, fmt.Errorf("locking %s: %w", path, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := d.check(); err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	current, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !os.SameFile(info, current) {
		return nil, errors.New("drive changed")
	}
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, err
	}
	success = true
	return &device{File: f, disk: d, size: size}, nil
}

func (d *device) Refresh() error {
	const blkRereadPartitions = 0x125f // BLKRRPART from linux/fs.h
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, d.Fd(), blkRereadPartitions, 0); errno != 0 {
		return fmt.Errorf("rereading partition table: %w", errno)
	}
	return nil
}

// Refuse updates if the kernel still exposes a different partition table.
func (d *device) CheckPartitions(expected []Extent) error {
	name := filepath.Base(d.disk.path)
	parts, err := partitions(name)
	if err != nil {
		return err
	}
	if len(parts) != len(expected) {
		return errors.New("expected BIOS, EFI and data partitions")
	}
	for i, p := range expected {
		dev := name + strconv.Itoa(i+1)
		if err := requireAttr(dev, "start", strconv.FormatInt(p.Start/SectorSize, 10)); err != nil {
			return err
		}
		if err := requireAttr(dev, "size", strconv.FormatInt(p.Size/SectorSize, 10)); err != nil {
			return err
		}
	}
	return nil
}
