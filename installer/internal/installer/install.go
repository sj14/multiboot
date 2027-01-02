package installer

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"

	exfat "github.com/go-filesystems/exfat"
	fat32 "github.com/go-filesystems/fat32"
	fs "github.com/go-filesystems/interface"
)

func validateAssets() error {
	if len(mbr) != 440 || len(core) == 0 || len(core) > biosSize*sector ||
		len(efi) == 0 || len(ia32EFI) == 0 || len(armEFI) == 0 || len(archive) == 0 || len(espImage) == 0 {
		return errors.New("missing or invalid boot assets; build with nix build .#go-installer")
	}
	return nil
}

func writeVerified(p partition, data []byte) error {
	if _, err := p.WriteAt(data, 0); err != nil {
		return err
	}
	if err := p.Sync(); err != nil {
		return err
	}
	check := make([]byte, len(data))
	if _, err := p.ReadAt(check, 0); err != nil {
		return err
	}
	if !bytes.Equal(check, data) {
		return fmt.Errorf("verification failed at byte %d", p.start)
	}
	return nil
}

func (l layout) format() error {
	image, err := gzip.NewReader(bytes.NewReader(espImage))
	if err != nil {
		return err
	}
	defer image.Close()
	// Clear old boot signatures (e.g. ISO9660 at 32 KiB) and the BIOS area.
	if _, err := l.disk.WriteAt(make([]byte, l.esp.start), 0); err != nil {
		return err
	}
	if err := l.writeGPT(); err != nil {
		return err
	}
	out := bufio.NewWriterSize(io.NewOffsetWriter(l.esp, 0), 1<<20)
	n, err := io.Copy(out, image)
	if err != nil {
		return err
	}
	if n != l.esp.size {
		return errors.New("wrong EFI image size")
	}
	if err := out.Flush(); err != nil {
		return err
	}
	data, err := exfat.FormatImage(l.data, l.data.size, exfat.FormatConfig{Label: "DTDATA"})
	if err != nil {
		return err
	}
	err = data.MkDir("/isos", 0755)
	if err == nil {
		err = data.MkDir("/efi", 0755)
	}
	if err := errors.Join(err, data.Close()); err != nil {
		return err
	}
	return l.disk.Sync()
}

func checkLabel(volume fs.Filesystem, label string) error {
	reader, ok := volume.(fs.LabelReader)
	if !ok || reader.Label() != label {
		return fmt.Errorf("expected volume label %s", label)
	}
	return nil
}

func (l layout) checkVolumes(update bool) error {
	// Never give a filesystem driver write access while validating an update.
	data, err := exfat.OpenReader(io.NewSectionReader(l.data, 0, l.data.size), l.data.size)
	if err != nil {
		return fmt.Errorf("expected exFAT data partition: %w", err)
	}
	defer data.Close()
	if err := checkLabel(data, "DTDATA"); err != nil {
		return err
	}
	esp, err := fat32.OpenReader(io.NewSectionReader(l.esp, 0, l.esp.size), l.esp.size)
	if err != nil {
		return fmt.Errorf("expected FAT32 EFI partition: %w", err)
	}
	defer esp.Close()
	if err := checkLabel(esp, "DISKTROVE"); err != nil {
		return err
	}
	if update {
		for _, path := range []string{"/EFI/BOOT/BOOTX64.EFI", "/BIOS.TAR"} {
			info, err := esp.Stat(path)
			if err != nil {
				return err
			}
			if info.Size() == 0 || info.Mode()&0170000 != 0100000 {
				return fmt.Errorf("invalid boot file %s", path)
			}
		}
	}
	return nil
}

func (l layout) writeBoot() error {
	buffer := &espBuffer{partition: l.esp, pages: make(map[int64]*espPage)}
	esp, err := fat32.OpenReader(buffer, l.esp.size)
	if err != nil {
		return err
	}
	if err := errors.Join(replaceFiles(esp, buffer), esp.Close()); err != nil {
		return err
	}
	if err := buffer.Sync(); err != nil {
		return err
	}
	if err := writeVerified(l.bios, core); err != nil {
		return err
	}
	// Leave the disk signature and protective partition table intact.
	return writeVerified(partition{l.disk.file, 0, 440}, mbr)
}

func replaceFiles(esp fs.Filesystem, buffer *espBuffer) error {
	opener, ok := esp.(fs.Opener)
	if !ok {
		return errors.New("FAT32 driver cannot open boot files")
	}
	files := []struct {
		temp, target string
		data         []byte
	}{
		{"/EFI/BOOT/NEW.EFI", "/EFI/BOOT/BOOTX64.EFI", efi},
		{"/EFI/BOOT/NEWIA32.EFI", "/EFI/BOOT/BOOTIA32.EFI", ia32EFI},
		{"/EFI/BOOT/NEWAA64.EFI", "/EFI/BOOT/BOOTAA64.EFI", armEFI},
		{"/NEW.TAR", "/BIOS.TAR", archive},
	}
	for _, file := range files {
		// WriteAt allocates all clusters in a single FAT scan. WriteFile
		// rescans from the beginning for every cluster of a large file.
		if err := esp.WriteFile(file.temp, nil, 0644); err != nil {
			return err
		}
		handle, err := opener.OpenFile(file.temp)
		if err != nil {
			return err
		}
		writer, ok := handle.(io.WriterAt)
		if !ok {
			handle.Close()
			return errors.New("FAT32 driver cannot write boot files")
		}
		_, err = writer.WriteAt(file.data, 0)
		if err := errors.Join(err, handle.Close()); err != nil {
			return err
		}
		if err := buffer.Sync(); err != nil {
			return err
		}
		got, err := esp.ReadFile(file.temp)
		if err != nil {
			return err
		}
		if !bytes.Equal(got, file.data) {
			return fmt.Errorf("verification failed: %s", file.temp)
		}
	}
	for _, file := range files {
		if err := esp.Rename(file.temp, file.target); err != nil {
			return err
		}
	}
	return nil
}
