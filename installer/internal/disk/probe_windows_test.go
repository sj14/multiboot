package disk

import (
	"encoding/binary"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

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
	paths, err := diskPaths()
	if err != nil || !slices.Contains(paths, path) {
		t.Fatalf("expected %s in %v: %v", path, paths, err)
	}
	if _, eligible, err := describeDisk(path); err != nil || eligible {
		t.Fatalf("VHD selection: eligible=%t error=%v", eligible, err)
	}
	if err := List(); err != nil {
		t.Fatal(err)
	}
	h, err := openDisk(path, windows.GENERIC_READ)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	desc, err := deviceDescriptor(h)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s: BusType=%d RemovableMedia=%t", path, binary.LittleEndian.Uint32(desc[28:]), desc[10] != 0)
	geometry, err := diskGeometry(h)
	if err != nil {
		t.Fatal(err)
	}
	sector := binary.LittleEndian.Uint32(geometry[20:])
	length := binary.LittleEndian.Uint64(geometry[24:])
	if sector != SectorSize || length != 64<<20 {
		t.Fatalf("%s: unexpected sector size %d or disk length %d", path, sector, length)
	}

	// Raw device I/O can require a sector-aligned buffer.
	buf := make([]byte, 8192)
	offset := -uintptr(unsafe.Pointer(&buf[0])) & 4095
	data := buf[offset : offset+4096]
	var n uint32
	if err := windows.ReadFile(h, data, &n, nil); err != nil {
		t.Fatal(err)
	}
	const marker = "multiboot-vhd-test"
	if int(n) != len(data) || string(data[:len(marker)]) != marker {
		t.Fatal("first sector does not match the test VHD")
	}
}

func TestRemovableUSB(t *testing.T) {
	desc := make([]byte, 36)
	desc[10] = 1
	desc[28] = 7
	if !removableUSB(desc) {
		t.Fatal("removable USB disk rejected")
	}
	for _, field := range []int{8, 10, 28} {
		invalid := slices.Clone(desc)
		invalid[field] ^= 1
		if removableUSB(invalid) {
			t.Errorf("accepted changed field at %d", field)
		}
	}
}

func TestSystemDiskRefused(t *testing.T) {
	value := os.Getenv("MULTIBOOT_TEST_SYSTEM_DISK")
	if value == "" {
		t.Skip("run tests/windows.ps1 to identify the Windows system disk")
	}
	number, err := strconv.ParseUint(value, 10, 32)
	if err != nil {
		t.Fatal(err)
	}
	// Query only the Storage module. Never open the system disk for writing.
	_, err = partitions(uint32(number), 0)
	if err == nil || !strings.Contains(err.Error(), "Refusing a boot, system") {
		t.Fatalf("expected a system disk refusal, got %v", err)
	}
}

func TestWindowsTargetPath(t *testing.T) {
	for _, path := range []string{"", "1", `C:`, `\\.\PhysicalDrive01`, `\\.\PhysicalDrive1\`, `\\.\PhysicalDrive-1`} {
		if _, err := Open(Target{Path: path}, nil); err == nil || !strings.Contains(err.Error(), "expected") {
			t.Errorf("path %q: %v", path, err)
		}
	}
}
