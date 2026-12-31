package disk

import (
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"testing"

	"golang.org/x/sys/windows"
)

// TestWindowsVHD uses the marked, read-only disk from tests/windows.ps1.
// Keep virtual disks out of the installer's removable-drive selection.
func TestWindowsVHD(t *testing.T) {
	value := os.Getenv("MULTIBOOT_TEST_DISK")
	if value == "" {
		t.Skip("run tests/windows.ps1 to attach the test VHD")
	}
	number, err := strconv.ParseUint(value, 10, 32)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf(`\\.\PhysicalDrive%d`, number)
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer windows.CloseHandle(h)

	query := func(code uint32, input *byte, size, minimum uint32) []byte {
		t.Helper()
		out := make([]byte, 4096)
		var n uint32
		err := windows.DeviceIoControl(h, code, input, size, &out[0], uint32(len(out)), &n, nil)
		if err != nil || n < minimum {
			t.Fatalf("%s ioctl %#x: %d bytes, error %v", path, code, n, err)
		}
		return out[:n]
	}

	// winioctl.h: DISK_GEOMETRY_EX starts with DISK_GEOMETRY and DiskSize.
	const ioctlDiskGetDriveGeometryEx = 0x700a0
	geometry := query(ioctlDiskGetDriveGeometryEx, nil, 0, 32)
	sector := binary.LittleEndian.Uint32(geometry[20:])
	length := binary.LittleEndian.Uint64(geometry[24:])
	if sector != SectorSize || length != 64<<20 {
		t.Fatalf("%s: unexpected sector size %d or disk length %d", path, sector, length)
	}

	// STORAGE_PROPERTY_QUERY: StorageDeviceProperty, PropertyStandardQuery.
	const ioctlStorageQueryProperty = 0x2d1400
	var property [12]byte
	desc := query(ioctlStorageQueryProperty, &property[0], uint32(len(property)), 36)
	bus := binary.LittleEndian.Uint32(desc[28:])
	t.Logf("%s: bytes=%d sector=%d BusType=%d RemovableMedia=%t", path, length, sector, bus, desc[10] != 0)

	var data [SectorSize]byte
	var n uint32
	if err := windows.ReadFile(h, data[:], &n, nil); err != nil {
		t.Fatal(err)
	}
	const marker = "multiboot-vhd-test"
	if n != SectorSize || string(data[:len(marker)]) != marker {
		t.Fatal("first sector does not match the test VHD")
	}
}
