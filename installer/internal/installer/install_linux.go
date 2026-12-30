package installer

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

func Install(path string, confirm func(string) error) error {
	if confirm == nil {
		return errors.New("installation requires confirmation")
	}
	return prepare(path, confirm)
}

func Update(path string) error { return prepare(path, nil) }

func prepare(path string, confirm func(string) error) error {
	if os.Geteuid() != 0 {
		return errors.New("run as root")
	}
	if err := validateAssets(); err != nil {
		return err
	}
	d, err := identify(path)
	if err != nil {
		return err
	}
	if confirm != nil {
		if err := confirm(path); err != nil {
			return err
		}
	}
	// Hold a single exclusive descriptor throughout. No partition device
	// nodes are reopened after confirmation, even after repartitioning.
	f, err := os.OpenFile(path, os.O_RDWR|syscall.O_EXCL|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return err
	}
	if err := d.check(); err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		return err
	}
	current, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !os.SameFile(info, current) {
		return errors.New("drive changed")
	}
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	l, err := newLayout(f, size)
	if err != nil {
		return err
	}
	if confirm != nil {
		if err := l.format(); err != nil {
			return fmt.Errorf("formatting: %w", err)
		}
	}
	if err := l.verifyGPT(); err != nil {
		return err
	}
	if confirm == nil {
		if err := d.checkPartitions(l); err != nil {
			return err
		}
	}
	if err := l.checkVolumes(confirm == nil); err != nil {
		return err
	}
	if err := l.writeBoot(); err != nil {
		return fmt.Errorf("writing boot files: %w", err)
	}
	if confirm != nil {
		const blkRereadPartitions = 0x125f // BLKRRPART from linux/fs.h
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), blkRereadPartitions, 0); errno != 0 {
			return fmt.Errorf("rereading partition table: %w", errno)
		}
	}
	fmt.Println("Done. Copy trusted images into /isos/ on MBDATA.")
	return nil
}

// Refuse updates if the kernel still exposes a different partition table.
func (d disk) checkPartitions(l layout) error {
	name := filepath.Base(d.path)
	parts, err := partitions(name)
	if err != nil {
		return err
	}
	if len(parts) != 3 {
		return errors.New("expected BIOS, EFI and data partitions")
	}
	for i, p := range []partition{l.bios, l.esp, l.data} {
		dev := name + strconv.Itoa(i+1)
		if err := requireAttr(dev, "start", strconv.FormatInt(p.start/sector, 10)); err != nil {
			return err
		}
		if err := requireAttr(dev, "size", strconv.FormatInt(p.size/sector, 10)); err != nil {
			return err
		}
	}
	return nil
}
