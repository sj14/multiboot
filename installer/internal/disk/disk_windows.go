package disk

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/sys/windows"
)

var physicalDrive = regexp.MustCompile(`^PhysicalDrive[0-9]+$`)

func diskPaths() ([]string, error) {
	for size := 4096; ; size *= 2 {
		buf := make([]uint16, size)
		n, err := windows.QueryDosDevice(nil, &buf[0], uint32(size))
		if err == windows.ERROR_INSUFFICIENT_BUFFER {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("QueryDosDevice: %w", err)
		}
		var paths []string
		buf = buf[:n]
		for len(buf) > 0 {
			end := slices.Index(buf, uint16(0))
			if end <= 0 {
				break
			}
			name := windows.UTF16ToString(buf[:end])
			if physicalDrive.MatchString(name) {
				paths = append(paths, `\\.\`+name)
			}
			buf = buf[end+1:]
		}
		slices.Sort(paths)
		return paths, nil
	}
}

func openDisk(path string, access uint32) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return windows.InvalidHandle, err
	}
	return windows.CreateFile(name, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil, windows.OPEN_EXISTING, 0, 0)
}

func query(h windows.Handle, code uint32, input *byte, size, minimum uint32) ([]byte, error) {
	out := make([]byte, 4096)
	var n uint32
	if err := windows.DeviceIoControl(h, code, input, size, &out[0], uint32(len(out)), &n, nil); err != nil {
		return nil, err
	}
	if n < minimum {
		return nil, fmt.Errorf("ioctl %#x: short response (%d bytes)", code, n)
	}
	return out[:n], nil
}

func descriptorText(desc []byte, field int) string {
	offset := binary.LittleEndian.Uint32(desc[field:])
	if offset < 36 || offset >= uint32(len(desc)) {
		return ""
	}
	text, _, _ := bytes.Cut(desc[offset:], []byte{0})
	return strings.TrimSpace(string(text))
}

func deviceDescriptor(h windows.Handle) ([]byte, error) {
	// STORAGE_PROPERTY_QUERY: StorageDeviceProperty, PropertyStandardQuery.
	const ioctlStorageQueryProperty = 0x2d1400
	var property [12]byte
	return query(h, ioctlStorageQueryProperty, &property[0], uint32(len(property)), 36)
}

func describeDisk(path string) (Drive, bool, error) {
	// Both queries use FILE_ANY_ACCESS. Listing needs no raw read permissions.
	h, err := openDisk(path, 0)
	if err != nil {
		return Drive{}, false, err
	}
	defer windows.CloseHandle(h)

	desc, err := deviceDescriptor(h)
	if err != nil {
		return Drive{}, false, err
	}
	if !removableUSB(desc) {
		return Drive{}, false, nil
	}
	d, err := identify(h, path, desc)
	if err != nil {
		d.Unavailable = err.Error()
	}
	return d, true, nil
}

func identify(h windows.Handle, path string, desc []byte) (Drive, error) {
	d := Drive{
		Target: Target{Path: path},
		Model:  descriptorText(desc, 16),
		Serial: descriptorText(desc, 24),
	}
	geometry, err := diskGeometry(h)
	if err != nil {
		return d, err
	}
	d.Bytes = binary.LittleEndian.Uint64(geometry[24:])
	if binary.LittleEndian.Uint32(geometry[20:]) != SectorSize || d.Bytes < 1<<30 || d.Bytes > 1<<63-1 {
		return d, fmt.Errorf("requires at least 1 GiB and 512-byte logical sectors")
	}
	const ioctlStorageGetDeviceNumberEx = 0x2d1084
	id, err := query(h, ioctlStorageGetDeviceNumberEx, nil, 0, 40)
	if err != nil {
		return d, fmt.Errorf("reading device identity: %w", err)
	}
	number := binary.LittleEndian.Uint32(id[16:])
	if path != fmt.Sprintf(`\\.\PhysicalDrive%d`, number) || bytes.Equal(id[20:36], make([]byte, 16)) {
		return d, fmt.Errorf("cannot verify physical drive identity")
	}
	// The GUID is persistent. Also bind a selection to the kernel disk
	// object, which Windows replaces when a USB device is reconnected.
	name, err := windows.UTF16PtrFromString(strings.TrimPrefix(path, `\\.\`))
	if err != nil {
		return d, err
	}
	var object [windows.MAX_PATH]uint16
	if _, err := windows.QueryDosDevice(name, &object[0], uint32(len(object))); err != nil {
		return d, err
	}
	d.Sequence = fmt.Sprintf("%x-%d-%s", id[20:36], d.Bytes, windows.UTF16ToString(object[:]))
	return d, nil
}

func removableUSB(desc []byte) bool {
	// STORAGE_DEVICE_DESCRIPTOR: direct-access device, removable, BusTypeUsb.
	return desc[8] == 0 && desc[10] != 0 && binary.LittleEndian.Uint32(desc[28:]) == 7
}

func diskGeometry(h windows.Handle) ([]byte, error) {
	const ioctlDiskGetDriveGeometryEx = 0x700a0
	return query(h, ioctlDiskGetDriveGeometryEx, nil, 0, 32)
}

func Drives() ([]Drive, error) {
	paths, err := diskPaths()
	if err != nil {
		return nil, err
	}
	var result []Drive
	for _, path := range paths {
		d, eligible, err := describeDisk(path)
		if err != nil {
			if err == windows.ERROR_FILE_NOT_FOUND || err == windows.ERROR_NOT_READY {
				continue
			}
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if eligible {
			result = append(result, d)
		}
	}
	return result, nil
}
