package installer

import (
	"errors"
	"fmt"

	"github.com/sj14/disktrove/installer/internal/disk"
)

func Install(path string, confirm func(string) error) error {
	if confirm == nil {
		return errors.New("installation requires confirmation")
	}
	return prepare(disk.Target{Path: path}, confirm)
}

func Update(path string) error { return prepare(disk.Target{Path: path}, nil) }

// RunSelected is the entry point of the privileged graphical installer helper.
func RunSelected(target disk.Target, action, confirmation string) error {
	if target.Sequence == "" {
		return errors.New("missing drive identity")
	}
	switch action {
	case "install":
		return prepare(target, func(path string) error {
			if confirmation != "ERASE "+path {
				return errors.New("incorrect erase confirmation")
			}
			return nil
		})
	case "update":
		return prepare(target, nil)
	default:
		return errors.New("unknown operation")
	}
}

func prepare(target disk.Target, confirm func(string) error) error {
	if err := validateAssets(); err != nil {
		return err
	}
	d, err := disk.Open(target, confirm)
	if err != nil {
		return err
	}
	defer d.Close()
	return apply(d, confirm == nil)
}

func apply(d disk.Device, update bool) error {
	l, err := newLayout(d, d.Size())
	if err != nil {
		return err
	}
	if !update {
		if err := l.format(); err != nil {
			return fmt.Errorf("formatting: %w", err)
		}
	}
	if err := l.verifyGPT(); err != nil {
		return err
	}
	if update {
		expected := []disk.Extent{
			{Start: l.bios.start, Size: l.bios.size},
			{Start: l.esp.start, Size: l.esp.size},
			{Start: l.data.start, Size: l.data.size},
		}
		if err := d.CheckPartitions(expected); err != nil {
			return err
		}
	}
	if err := l.checkVolumes(update); err != nil {
		return err
	}
	if err := l.writeBoot(); err != nil {
		return fmt.Errorf("writing boot files: %w", err)
	}
	if !update {
		if err := d.Refresh(); err != nil {
			return err
		}
	}
	fmt.Println("Done. Copy trusted ISOs to /isos/ or EFI files to /efi/ on DTDATA.")
	return nil
}
