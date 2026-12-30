package installer

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	biosType = "21686148-6449-6e6f-744e-656564454649"
	efiType  = "c12a7328-f81f-11d2-ba4b-00a0c93ec93b"
	dataType = "ebd0a0a2-b9e5-4433-87c0-68b6b72699c7"
	layout   = `label: gpt
start=2048, size=2MiB, type=` + biosType + `, name=MultibootBIOS
size=256MiB, type=U, name=MultibootEFI
type=` + dataType + `, name=MultibootData
`
)

type assets struct {
	efi, archive, core, mbr string
}

func loadAssets() (assets, error) {
	bios := os.Getenv("BIOS")
	if bios == "" {
		return assets{}, errors.New("missing BIOS directory")
	}
	a := assets{
		efi:     os.Getenv("EFI"),
		archive: filepath.Join(bios, "BIOS.TAR"),
		core:    filepath.Join(bios, "core.img"),
		mbr:     filepath.Join(bios, "mbr.bin"),
	}
	for _, path := range []string{a.efi, a.archive, a.core, a.mbr} {
		f, err := os.Open(path)
		if err != nil {
			return assets{}, err
		}
		info, err := f.Stat()
		f.Close()
		if err != nil {
			return assets{}, err
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return assets{}, fmt.Errorf("invalid boot file: %s", path)
		}
		if path == a.mbr && info.Size() != 440 {
			return assets{}, errors.New("invalid MBR code size")
		}
		if path == a.core && info.Size() > 2<<20 {
			return assets{}, errors.New("BIOS image too large")
		}
	}
	return a, nil
}

func Install(path string, confirm func(string) error) error {
	if confirm == nil {
		return errors.New("installation requires confirmation")
	}
	return prepare(path, confirm)
}

func Update(path string) error {
	return prepare(path, nil)
}

func prepare(path string, confirm func(string) error) error {
	if os.Geteuid() != 0 {
		return errors.New("run as root")
	}
	a, err := loadAssets()
	if err != nil {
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
		if err := d.format(); err != nil {
			return err
		}
	}
	if err := d.verifyLayout(); err != nil {
		return err
	}
	files := []struct{ source, temp, target string }{
		{a.efi, "::EFI/BOOT/NEW.EFI", "::EFI/BOOT/BOOTX64.EFI"},
		{a.archive, "::NEW.TAR", "::BIOS.TAR"},
	}
	esp := path + "2"
	if confirm == nil {
		for _, file := range files {
			if _, err := output("mdir", "-i", esp, file.target); err != nil {
				return err
			}
		}
	}
	if err := d.check(); err != nil {
		return err
	}
	for _, file := range files {
		if err := run("mcopy", "-o", "-i", esp, file.source, file.temp); err != nil {
			return err
		}
		if err := compareEFI(esp, file.temp, file.source); err != nil {
			return err
		}
	}
	for _, file := range files {
		if err := run("mren", "-o", "-i", esp, file.temp, file.target); err != nil {
			return err
		}
	}
	if err := run("sync", esp); err != nil {
		return err
	}
	if err := d.writeBIOS(a.core, path+"1", 2<<20); err != nil {
		return err
	}
	if err := d.writeBIOS(a.mbr, path, 440); err != nil {
		return err
	}
	fmt.Println("Done. Copy trusted images into /isos/ on MBDATA.")
	return nil
}

func (d disk) format() error {
	if err := d.check(); err != nil {
		return err
	}
	cmd := exec.Command("sfdisk", "--lock=yes", "--wipe", "always", "--wipe-partitions", "always", d.path)
	cmd.Stdin = strings.NewReader(layout)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("sfdisk: %w", err)
	}
	if err := run("udevadm", "settle"); err != nil {
		return err
	}
	esp, data := d.path+"2", d.path+"3"
	if err := d.check(); err != nil {
		return err
	}
	if err := run("mkfs.vfat", "-F", "32", "-n", "MULTIBOOT", esp); err != nil {
		return err
	}
	if err := d.check(); err != nil {
		return err
	}
	if err := run("mkfs.exfat", "-L", "MBDATA", data); err != nil {
		return err
	}
	if err := createISODir(data); err != nil {
		return err
	}
	if err := d.check(); err != nil {
		return err
	}
	return run("mmd", "-i", esp, "::EFI", "::EFI/BOOT")
}

func createISODir(data string) error {
	dir, err := os.MkdirTemp("/tmp", "multiboot-")
	if err != nil {
		return err
	}
	defer os.Remove(dir)
	if err := run("mount", "-t", "exfat", "-o", "nodev,nosuid,noexec", data, dir); err != nil {
		return err
	}
	err = os.Mkdir(filepath.Join(dir, "isos"), 0755)
	return errors.Join(err, run("umount", dir))
}

func (d disk) verifyLayout() error {
	if err := d.check(); err != nil {
		return err
	}
	if err := expect("gpt", "blkid", "-p", "-s", "PTTYPE", "-o", "value", d.path); err != nil {
		return err
	}
	if err := run("sfdisk", "--verify", d.path); err != nil {
		return err
	}
	bios, esp, data := d.path+"1", d.path+"2", d.path+"3"
	names := strings.Join([]string{d.path, bios, esp, data}, "\n")
	if err := expect(names, "lsblk", "-nrpo", "NAME", d.path); err != nil {
		return err
	}
	start, err := os.ReadFile(filepath.Join("/sys/class/block", filepath.Base(bios), "start"))
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(start)) != "2048" {
		return errors.New("unexpected BIOS start sector")
	}
	if err := expect("2097152", "blockdev", "--getsize64", bios); err != nil {
		return err
	}
	if err := expect("268435456", "blockdev", "--getsize64", esp); err != nil {
		return err
	}
	for i, want := range []string{biosType, efiType, dataType} {
		got, err := output("sfdisk", "--part-type", d.path, fmt.Sprint(i+1))
		if err != nil {
			return err
		}
		if !strings.EqualFold(got, want) {
			return fmt.Errorf("unexpected partition type: %s%d", d.path, i+1)
		}
	}
	for _, fs := range []struct{ path, kind, label string }{
		{esp, "vfat", "MULTIBOOT"},
		{data, "exfat", "MBDATA"},
	} {
		if err := expect(fs.kind, "blkid", "-p", "-s", "TYPE", "-o", "value", fs.path); err != nil {
			return err
		}
		if err := expect(fs.label, "blkid", "-p", "-s", "LABEL", "-o", "value", fs.path); err != nil {
			return err
		}
	}
	return nil
}

func compareEFI(esp, temp, source string) error {
	read := exec.Command("mtype", "-i", esp, temp)
	read.Stderr = os.Stderr
	stream, err := read.StdoutPipe()
	if err != nil {
		return err
	}
	if err := read.Start(); err != nil {
		return err
	}
	cmp := exec.Command("cmp", "-", source)
	cmp.Stdin, cmp.Stdout, cmp.Stderr = stream, os.Stdout, os.Stderr
	err = cmp.Run()
	stream.Close()
	if err := errors.Join(err, read.Wait()); err != nil {
		return fmt.Errorf("verifying %s: %w", temp, err)
	}
	return nil
}

func (d disk) writeBIOS(source, target string, limit int64) error {
	if err := d.check(); err != nil {
		return err
	}
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	// Bound the write even if the source grows after validation.
	if err := run("dd", "if="+source, "of="+target, fmt.Sprintf("count=%dB", limit), "conv=notrunc,fsync", "status=none"); err != nil {
		return err
	}
	return run("cmp", "-n", fmt.Sprint(info.Size()), source, target)
}
