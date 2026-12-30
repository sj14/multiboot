package installer

import (
	"errors"
	"fmt"

	"github.com/sj14/multiboot/installer/internal/disk"
)

func Install(path string, confirm func(string) error) error {
	if confirm == nil {
		return errors.New("installation requires confirmation")
	}
	return prepare(path, confirm)
}

func Update(path string) error { return prepare(path, nil) }

func prepare(path string, confirm func(string) error) error {
	if err := validateAssets(); err != nil {
		return err
	}
	d, err := disk.Open(path, confirm)
	if err != nil {
		return err
	}
	defer d.Close()
	l, err := newLayout(d, d.Size())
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
		expected := []disk.Extent{
			{Start: l.bios.start, Size: l.bios.size},
			{Start: l.esp.start, Size: l.esp.size},
			{Start: l.data.start, Size: l.data.size},
		}
		if err := d.CheckPartitions(expected); err != nil {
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
		if err := d.Refresh(); err != nil {
			return err
		}
	}
	fmt.Println("Done. Copy trusted images into /isos/ on MBDATA.")
	return nil
}
