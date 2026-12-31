package disk

import (
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

//go:embed storage.ps1
var storageScript string

type partitionInfo struct {
	Extent
	Volume string
}

func partitions(number uint32, size uint64) ([]partitionInfo, error) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, err
	}
	ps := filepath.Join(system, `WindowsPowerShell\v1.0\powershell.exe`)
	script := fmt.Sprintf("$number = %d\n", number) + storageScript
	cmd := exec.Command(ps, "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &windows.SysProcAttr{HideWindow: true}
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("checking disk safety: %w: %s", err, output)
	}
	var info struct {
		Size  uint64
		Parts []partitionInfo
	}
	if err := json.Unmarshal(output, &info); err != nil {
		return nil, fmt.Errorf("reading Windows storage information: %w", err)
	}
	if info.Size != size {
		return nil, errors.New("disk size changed")
	}
	return info.Parts, nil
}

type device struct {
	h          windows.Handle
	size       int64
	parts      []partitionInfo
	locks      []windows.Handle
	mu         sync.Mutex
	buffer     []byte
	lastSector [SectorSize]byte
	lastEnd    int64
}

func Open(target Target, confirm func(string) error) (Device, error) {
	d, err := openTarget(target, confirm, removableUSB)
	if err != nil {
		return nil, err
	}
	return d, nil
}

func openTarget(target Target, confirm func(string) error, allowed func([]byte) bool) (*device, error) {
	const prefix = `\\.\PhysicalDrive`
	number, err := strconv.ParseUint(strings.TrimPrefix(target.Path, prefix), 10, 32)
	if err != nil || target.Path != fmt.Sprintf("%s%d", prefix, number) {
		return nil, errors.New(`expected \\.\PhysicalDriveN`)
	}
	if !windows.GetCurrentProcessToken().IsElevated() {
		return nil, errors.New("run Multiboot as administrator")
	}
	// Keep the same handle from identification through the last write.
	h, err := openDisk(target.Path, windows.GENERIC_READ|windows.GENERIC_WRITE)
	if err != nil {
		return nil, err
	}
	d := &device{h: h}
	ready := false
	defer func() {
		if !ready {
			d.Close()
		}
	}()
	desc, err := deviceDescriptor(h)
	if err != nil {
		return nil, err
	}
	if !allowed(desc) {
		return nil, errors.New("expected a removable USB disk")
	}
	drive, err := identify(h, target.Path, desc)
	if err != nil {
		return nil, err
	}
	if target.Sequence != "" && target.Sequence != drive.Sequence {
		return nil, errors.New("drive changed; refresh the drive list")
	}
	d.size = int64(drive.Bytes)
	if target.Sequence == "" {
		fmt.Printf("%s  %.2f GiB  model %q  serial %q\n", drive.Path, float64(drive.Bytes)/(1<<30), drive.Model, drive.Serial)
	}
	if confirm != nil {
		if err := confirm(drive.Path); err != nil {
			return nil, err
		}
	}
	d.parts, err = partitions(uint32(number), drive.Bytes)
	if err != nil {
		return nil, err
	}
	if err := d.lockVolumes(uint32(number)); err != nil {
		return nil, err
	}
	current, err := identify(h, target.Path, desc)
	if err != nil || current.Sequence != drive.Sequence {
		return nil, errors.New("drive changed during preparation")
	}
	ready = true
	return d, nil
}

func control(h windows.Handle, code uint32) error {
	var n uint32
	return windows.DeviceIoControl(h, code, nil, 0, nil, 0, &n, nil)
}

var volumePath = regexp.MustCompile(`^\\\\\?\\Volume\{[0-9a-fA-F-]{36}\}\\$`)

func (d *device) lockVolumes(number uint32) error {
	const (
		ioctlVolumeGetVolumeDiskExtents = 0x560000
		fsctlLockVolume                 = 0x90018
		fsctlDismountVolume             = 0x90020
	)
	for _, p := range d.parts {
		if p.Volume == "" {
			continue
		}
		if !volumePath.MatchString(p.Volume) {
			return errors.New("invalid volume GUID path")
		}
		h, err := openDisk(strings.TrimSuffix(p.Volume, `\`), windows.GENERIC_READ|windows.GENERIC_WRITE)
		if err != nil {
			return fmt.Errorf("opening %s: %w", p.Volume, err)
		}
		d.locks = append(d.locks, h)
		buf, err := query(h, ioctlVolumeGetVolumeDiskExtents, nil, 0, 32)
		if err != nil {
			return fmt.Errorf("checking volume extents: %w", err)
		}
		le := binary.LittleEndian
		if le.Uint32(buf) != 1 || le.Uint32(buf[8:]) != number ||
			le.Uint64(buf[16:]) != uint64(p.Start) || le.Uint64(buf[24:]) != uint64(p.Size) {
			return errors.New("volume does not match the selected partition")
		}
		if err := control(h, fsctlLockVolume); err != nil {
			return fmt.Errorf("locking %s (close open files): %w", p.Volume, err)
		}
	}
	for _, h := range d.locks {
		if err := control(h, fsctlDismountVolume); err != nil {
			return fmt.Errorf("dismounting volume: %w", err)
		}
	}
	return nil
}

func (d *device) Close() error {
	err := windows.CloseHandle(d.h)
	for _, h := range d.locks {
		err = errors.Join(err, windows.CloseHandle(h))
	}
	return err
}

func (d *device) Size() int64 { return d.size }
func (d *device) Sync() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.lastEnd = 0
	return windows.FlushFileBuffers(d.h)
}

func (d *device) ReadAt(buf []byte, off int64) (int, error) {
	return d.transfer(buf, off, false)
}

func (d *device) WriteAt(buf []byte, off int64) (int, error) {
	return d.transfer(buf, off, true)
}

func (d *device) transfer(buf []byte, off int64, write bool) (int, error) {
	if off < 0 || off > d.size-int64(len(buf)) || off%SectorSize != 0 || len(buf)%SectorSize != 0 {
		return 0, errors.New("invalid raw disk transfer")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	// FAT scans read each four-byte entry separately. Reuse that sector
	// until the next write or flush; verification must read the device.
	if !write && len(buf) == SectorSize && off+SectorSize == d.lastEnd {
		return copy(buf, d.lastSector[:]), nil
	}
	if write {
		d.lastEnd = 0
	}
	// Physical disks can require aligned addresses as well as aligned offsets.
	if d.buffer == nil {
		const chunk = 1 << 20
		b := make([]byte, chunk+4095)
		start := -uintptr(unsafe.Pointer(&b[0])) & 4095
		d.buffer = b[start : start+chunk]
	}
	if _, err := windows.Seek(d.h, off, io.SeekStart); err != nil {
		return 0, err
	}
	done := 0
	for done < len(buf) {
		block := d.buffer[:min(len(buf)-done, len(d.buffer))]
		var n uint32
		var err error
		if write {
			copy(block, buf[done:])
			err = windows.WriteFile(d.h, block, &n, nil)
		} else {
			err = windows.ReadFile(d.h, block, &n, nil)
			copy(buf[done:], block[:n])
		}
		done += int(n)
		if err != nil {
			return done, fmt.Errorf("disk I/O at byte %d: %w", off+int64(done), err)
		}
		if int(n) != len(block) {
			if write {
				return done, io.ErrShortWrite
			}
			return done, io.ErrUnexpectedEOF
		}
	}
	if !write && len(buf) == SectorSize {
		copy(d.lastSector[:], buf)
		d.lastEnd = off + SectorSize
	}
	return done, nil
}

func (d *device) Refresh() error {
	const ioctlDiskUpdateProperties = 0x70140
	if err := d.Sync(); err != nil {
		return err
	}
	return control(d.h, ioctlDiskUpdateProperties)
}

func (d *device) CheckPartitions(expected []Extent) error {
	if len(expected) != len(d.parts) {
		return errors.New("expected BIOS, EFI and data partitions")
	}
	for i, want := range expected {
		if d.parts[i].Extent != want {
			return fmt.Errorf("unexpected extent for partition %d", i+1)
		}
	}
	if len(d.parts) == 0 || d.parts[len(d.parts)-1].Volume == "" {
		return errors.New("cannot verify lock on the data volume")
	}
	return nil
}
