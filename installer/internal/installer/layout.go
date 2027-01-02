package installer

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"

	"github.com/go-volumes/gpt"
	"github.com/sj14/disktrove/installer/internal/disk"
)

const (
	sector     = disk.SectorSize
	biosStart  = 2048
	biosSize   = 4096
	efiStart   = biosStart + biosSize
	efiSize    = (128 << 20) / sector
	dataStart  = efiStart + efiSize
	entryBytes = 128 * 128
)

var le = binary.LittleEndian

type partition struct {
	file        disk.Storage
	start, size int64 // bytes
}

func (p partition) ReadAt(buf []byte, off int64) (int, error) {
	if off < 0 || off > p.size-int64(len(buf)) {
		return 0, io.ErrUnexpectedEOF
	}
	return p.file.ReadAt(buf, p.start+off)
}

func (p partition) WriteAt(buf []byte, off int64) (int, error) {
	if off < 0 || off > p.size-int64(len(buf)) {
		return 0, io.ErrShortWrite
	}
	return p.file.WriteAt(buf, p.start+off)
}

func (p partition) Sync() error { return p.file.Sync() }

type layout struct {
	disk, bios, esp, data partition
}

func newLayout(f disk.Storage, size int64) (layout, error) {
	if size < 1<<30 || size%sector != 0 {
		return layout{}, errors.New("invalid disk size")
	}
	// Leave room for the backup GPT and align the exFAT end to a MiB.
	const mib = 1 << 20
	dataEnd := (size - 33*sector) / mib * mib
	f = disk.Aligned(f)
	return layout{
		disk: partition{f, 0, size},
		bios: partition{f, biosStart * sector, biosSize * sector},
		esp:  partition{f, efiStart * sector, efiSize * sector},
		data: partition{f, dataStart * sector, dataEnd - dataStart*sector},
	}, nil
}

var specs = []struct{ name, guid string }{
	{"DiskTroveBIOS", "21686148-6449-6e6f-744e-656564454649"},
	{"DiskTroveEFI", "c12a7328-f81f-11d2-ba4b-00a0c93ec93b"},
	{"DiskTroveData", "ebd0a0a2-b9e5-4433-87c0-68b6b72699c7"},
}

func randomGUID() []byte {
	id := make([]byte, 16)
	rand.Read(id)
	id[7] = id[7]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	return id
}

// Only the standard 128-entry GPT used by both DiskTrove installers is supported.
func (l layout) writeGPT() error {
	last := uint64(l.disk.size/sector - 1)
	mbr := make([]byte, sector)
	copy(mbr[447:], []byte{0, 2, 0, 0xee, 0xff, 0xff, 0xff})
	le.PutUint32(mbr[454:], 1)
	le.PutUint32(mbr[458:], uint32(min(last, 0xffffffff)))
	mbr[510], mbr[511] = 0x55, 0xaa
	if _, err := l.disk.WriteAt(mbr, 0); err != nil {
		return err
	}
	entries := make([]byte, entryBytes)
	for i, p := range []partition{l.bios, l.esp, l.data} {
		e := entries[i*128:]
		id, err := gpt.ParseUUID(specs[i].guid)
		if err != nil {
			return err
		}
		copy(e, id[:])
		copy(e[16:], randomGUID())
		le.PutUint64(e[32:], uint64(p.start/sector))
		le.PutUint64(e[40:], uint64((p.start+p.size)/sector-1))
		for j, c := range specs[i].name {
			le.PutUint16(e[56+j*2:], uint16(c))
		}
	}
	diskID := randomGUID()
	for _, pos := range []struct{ here, other, array uint64 }{{last, 1, last - 32}, {1, last, 2}} {
		h := make([]byte, sector)
		copy(h, "EFI PART")
		le.PutUint32(h[8:], 0x10000)
		le.PutUint32(h[12:], 92)
		le.PutUint64(h[24:], pos.here)
		le.PutUint64(h[32:], pos.other)
		le.PutUint64(h[40:], biosStart)
		le.PutUint64(h[48:], last-33)
		copy(h[56:], diskID)
		le.PutUint64(h[72:], pos.array)
		le.PutUint32(h[80:], 128)
		le.PutUint32(h[84:], 128)
		le.PutUint32(h[88:], crc32.ChecksumIEEE(entries))
		le.PutUint32(h[16:], crc32.ChecksumIEEE(h[:92]))
		if _, err := l.disk.WriteAt(entries, int64(pos.array)*sector); err != nil {
			return err
		}
		if _, err := l.disk.WriteAt(h, int64(pos.here)*sector); err != nil {
			return err
		}
	}
	return l.disk.Sync()
}

func (l *layout) verifyGPT() error {
	mbr := make([]byte, sector)
	if _, err := l.disk.ReadAt(mbr, 0); err != nil {
		return err
	}
	if mbr[450] != 0xee || le.Uint16(mbr[510:]) != 0xaa55 || le.Uint32(mbr[454:]) != 1 || !bytes.Equal(mbr[462:510], make([]byte, 48)) {
		return errors.New("expected protective MBR")
	}
	last := uint64(l.disk.size/sector - 1)
	var primary, entries []byte
	for _, pos := range []struct{ here, other, array uint64 }{{1, last, 2}, {last, 1, last - 32}} {
		h := make([]byte, sector)
		if _, err := l.disk.ReadAt(h, int64(pos.here)*sector); err != nil {
			return err
		}
		sum := le.Uint32(h[16:])
		clear(h[16:20])
		if string(h[:8]) != "EFI PART" || le.Uint32(h[8:]) != 0x10000 || le.Uint32(h[12:]) != 92 ||
			crc32.ChecksumIEEE(h[:92]) != sum || le.Uint64(h[24:]) != pos.here || le.Uint64(h[32:]) != pos.other ||
			le.Uint64(h[40:]) < 34 || le.Uint64(h[40:]) > biosStart || le.Uint64(h[48:]) != last-33 ||
			le.Uint64(h[72:]) != pos.array || le.Uint32(h[80:]) != 128 || le.Uint32(h[84:]) != 128 {
			return fmt.Errorf("invalid GPT header at sector %d", pos.here)
		}
		buf := make([]byte, entryBytes)
		if _, err := l.disk.ReadAt(buf, int64(pos.array)*sector); err != nil {
			return err
		}
		if crc32.ChecksumIEEE(buf) != le.Uint32(h[88:]) {
			return errors.New("invalid GPT entry checksum")
		}
		if primary != nil && (!bytes.Equal(primary[40:72], h[40:72]) || !bytes.Equal(entries, buf)) {
			return errors.New("GPT copies disagree")
		}
		primary, entries = h, buf
	}
	// Keep the original partition boundaries when updating older drives.
	const oldESPSize = 256 << 20
	if le.Uint64(entries[128+40:]) == efiStart+oldESPSize/sector-1 {
		l.esp.size = oldESPSize
		l.data.start = l.esp.start + l.esp.size
	}
	for i, p := range []partition{l.bios, l.esp, l.data} {
		e := entries[i*128:]
		id, err := gpt.ParseUUID(specs[i].guid)
		if err != nil {
			return err
		}
		if !bytes.Equal(e[:16], id[:]) || le.Uint64(e[32:]) != uint64(p.start/sector) {
			return fmt.Errorf("unexpected partition %d", i+1)
		}
		end := le.Uint64(e[40:])
		if i == 2 {
			// sfdisk may leave alignment padding before the backup GPT.
			start := uint64(p.start / sector)
			if end < start || end > last-33 {
				return errors.New("invalid data partition extent")
			}
			l.data.size = int64(end+1-start) * sector
		} else if end != uint64((p.start+p.size)/sector-1) {
			return fmt.Errorf("unexpected partition %d size", i+1)
		}
	}
	if !bytes.Equal(entries[384:], make([]byte, entryBytes-384)) {
		return errors.New("unexpected additional partitions")
	}
	return nil
}
