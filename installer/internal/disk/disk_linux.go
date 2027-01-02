package disk

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
)

const blockDir = "/sys/class/block"

var diskPath = regexp.MustCompile(`^/dev/sd[a-z]+$`)

type disk struct {
	path, id, sequence string
}

func attr(name, key string) (string, error) {
	b, err := os.ReadFile(filepath.Join(blockDir, name, key))
	return strings.TrimSpace(string(b)), err
}

func requireAttr(name, key, want string) error {
	got, err := attr(name, key)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("%s: expected %s=%s, got %q", name, key, want, got)
	}
	return nil
}

// Linux reports sysfs sizes in 512-byte units regardless of logical sector size.
func sectors(name string) (uint64, error) {
	s, err := attr(name, "size")
	if err != nil {
		return 0, err
	}
	return strconv.ParseUint(s, 10, 64)
}

func deviceID(path string) (string, error) {
	var st syscall.Stat_t
	if err := syscall.Lstat(path, &st); err != nil {
		return "", err
	}
	if st.Mode&syscall.S_IFMT != syscall.S_IFBLK {
		return "", fmt.Errorf("%s is not a block device", path)
	}
	// Linux dev_t splits the minor number around the 12-bit major.
	major := (st.Rdev >> 8) & 0xfff
	minor := (st.Rdev & 0xff) | ((st.Rdev >> 12) & 0xfff00)
	id := fmt.Sprintf("%d:%d", major, minor)
	return id, requireAttr(filepath.Base(path), "dev", id)
}

func usbParent(name string) (string, error) {
	dir, err := filepath.EvalSymlinks(filepath.Join(blockDir, name))
	if err != nil {
		return "", err
	}
	for ; dir != "/"; dir = filepath.Dir(dir) {
		subsystem, err := os.Readlink(filepath.Join(dir, "subsystem"))
		if err == nil && filepath.Base(subsystem) == "usb" {
			if _, err := os.Stat(filepath.Join(dir, "idVendor")); err == nil {
				return dir, nil
			}
		}
	}
	return "", nil
}

func partitions(name string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(blockDir, name))
	if err != nil {
		return nil, err
	}
	var parts []string
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), name) {
			continue
		}
		_, err := os.Stat(filepath.Join(blockDir, name, entry.Name(), "partition"))
		if err == nil {
			parts = append(parts, entry.Name())
		} else if !os.IsNotExist(err) {
			return nil, err
		}
	}
	return parts, nil
}

func usage() (map[string]string, error) {
	mounts, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	swaps, err := os.ReadFile("/proc/swaps")
	if err != nil {
		return nil, err
	}
	return parseUsage(string(mounts), string(swaps))
}

func parseUsage(mounts, swaps string) (map[string]string, error) {
	used := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSpace(mounts), "\n") {
		before, after, ok := strings.Cut(line, " - ")
		fields, fs := strings.Fields(before), strings.Fields(after)
		if !ok || len(fields) < 6 || len(fs) < 3 {
			return nil, errors.New("invalid mountinfo")
		}
		used[fields[2]] = fields[4]
		// Some filesystems (e.g. btrfs) use an anonymous device number.
		used[fs[1]] = fields[4]
	}
	for _, line := range strings.Split(strings.TrimSpace(swaps), "\n")[1:] {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return nil, errors.New("invalid swap entry")
		}
		used[fields[0]] = "[SWAP]"
	}
	return used, nil
}

func printDisks(names []string, used map[string]string) error {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "PATH\tGiB\tUSB\tRM\tRO\tMODEL\tSERIAL\tMOUNT")
	for _, name := range names {
		if err := printDisk(w, name, used); err != nil {
			return err
		}
	}
	return w.Flush()
}

func description(name, usb string) (string, string) {
	model, _ := attr(name, "device/model")
	serial, _ := attr(name, "device/serial")
	if usb != "" {
		if b, err := os.ReadFile(filepath.Join(usb, "serial")); err == nil {
			serial = strings.TrimSpace(string(b))
		}
	}
	return model, serial
}

// Drives includes busy USB sticks so the GUI can explain why they are disabled.
func Drives() ([]Drive, error) {
	entries, err := os.ReadDir(blockDir)
	if err != nil {
		return nil, err
	}
	var drives []Drive
	for _, entry := range entries {
		name := entry.Name()
		path := "/dev/" + name
		if !diskPath.MatchString(path) {
			continue
		}
		usb, err := usbParent(name)
		if err != nil || usb == "" || requireAttr(name, "removable", "1") != nil {
			continue
		}
		d, err := identify(path)
		drive := Drive{Target: Target{Path: path, Sequence: d.sequence}}
		drive.Model, drive.Serial = description(name, usb)
		size, sizeErr := sectors(name)
		drive.Bytes = size * SectorSize
		if err != nil {
			drive.Unavailable = err.Error()
		} else if sizeErr != nil || requireAttr(name, "diskseq", d.sequence) != nil {
			drive.Unavailable = "Drive changed. Refresh the list."
		}
		drives = append(drives, drive)
	}
	return drives, nil
}

func printDisk(w *tabwriter.Writer, name string, used map[string]string) error {
	usb, err := usbParent(name)
	if err != nil {
		return err
	}
	model, serial := description(name, usb)
	parts, err := partitions(name)
	if err != nil {
		return err
	}
	for _, dev := range append([]string{name}, parts...) {
		size, err := sectors(dev)
		if err != nil {
			return err
		}
		id, err := attr(dev, "dev")
		if err != nil {
			return err
		}
		rm, _ := attr(name, "removable")
		ro, _ := attr(dev, "ro")
		mount := used[id]
		if mount == "" {
			mount = used["/dev/"+dev]
		}
		fmt.Fprintf(w, "/dev/%s\t%.2f\t%t\t%s\t%s\t%q\t%q\t%s\n", dev, float64(size)/(1<<21), usb != "", rm, ro, model, serial, mount)
		model, serial = "", ""
	}
	return nil
}

func List() error {
	used, err := usage()
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(blockDir)
	if err != nil {
		return err
	}
	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if _, err := attr(name, "partition"); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		size, err := sectors(name)
		if err != nil {
			return err
		}
		if size > 0 {
			names = append(names, name)
		}
	}
	return printDisks(names, used)
}

func identify(path string) (disk, error) {
	if !diskPath.MatchString(path) {
		return disk{}, errors.New("expected a whole /dev/sdX USB disk")
	}
	id, err := deviceID(path)
	if err != nil {
		return disk{}, err
	}
	name := filepath.Base(path)
	seq, err := attr(name, "diskseq")
	if err != nil {
		return disk{}, err
	}
	if n, err := strconv.ParseUint(seq, 10, 64); err != nil || n == 0 {
		return disk{}, errors.New("cannot identify disk reliably")
	}
	d := disk{path, id, seq}
	if err := d.check(); err != nil {
		return disk{}, err
	}
	return d, nil
}

func (d disk) check() error {
	name := filepath.Base(d.path)
	usb, err := usbParent(name)
	if err != nil {
		return err
	}
	if usb == "" {
		return errors.New("expected USB storage")
	}
	if err := requireAttr(name, "removable", "1"); err != nil {
		return err
	}
	if err := requireAttr(name, "ro", "0"); err != nil {
		return err
	}
	if err := requireAttr(name, "queue/logical_block_size", "512"); err != nil {
		return err
	}
	size, err := sectors(name)
	if err != nil {
		return err
	}
	if size == 0 {
		return fmt.Errorf("%s: Linux reports 0 bytes; reconnect the drive, unmount its partitions without ejecting it, then check the drive path again", d.path)
	}
	if size < 1<<21 {
		return errors.New("minimum size: 1 GiB")
	}
	parts, err := partitions(name)
	if err != nil {
		return err
	}
	used, err := usage()
	if err != nil {
		return err
	}
	for _, dev := range append([]string{name}, parts...) {
		path := "/dev/" + dev
		id, err := deviceID(path)
		if err != nil {
			return err
		}
		if dev == name && id != d.id {
			return errors.New("drive changed")
		}
		if used[id] != "" || used[path] != "" {
			return fmt.Errorf("mounted or in use: %s", path)
		}
		holders, err := os.ReadDir(filepath.Join(blockDir, dev, "holders"))
		if err != nil {
			return err
		}
		if len(holders) != 0 {
			return fmt.Errorf("active holders: %s", path)
		}
	}
	return requireAttr(name, "diskseq", d.sequence)
}
