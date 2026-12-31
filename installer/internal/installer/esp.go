package installer

import (
	"io"
	"slices"
)

// The FAT driver accesses individual four-byte entries and 512-byte clusters.
// Batch them only within the fixed-size EFI partition. Drop all cached data
// at each verification boundary so readback still goes to the device.
const pageSize = 64 << 10

type espPage struct {
	data  [pageSize]byte
	dirty bool
}

type espBuffer struct {
	partition
	pages map[int64]*espPage
}

func (b *espBuffer) ReadAt(buf []byte, off int64) (int, error) {
	return b.transfer(buf, off, false)
}

func (b *espBuffer) WriteAt(buf []byte, off int64) (int, error) {
	return b.transfer(buf, off, true)
}

func (b *espBuffer) transfer(buf []byte, off int64, write bool) (int, error) {
	if off < 0 || off > b.size-int64(len(buf)) {
		if write {
			return 0, io.ErrShortWrite
		}
		return 0, io.ErrUnexpectedEOF
	}
	done := 0
	for done < len(buf) {
		start := off / pageSize * pageSize
		p := b.pages[start]
		if p == nil {
			p = new(espPage)
			if _, err := b.partition.ReadAt(p.data[:], start); err != nil {
				return done, err
			}
			b.pages[start] = p
		}
		data := p.data[off-start:]
		var n int
		if write {
			n = copy(data, buf[done:])
			p.dirty = true
		} else {
			n = copy(buf[done:], data)
		}
		off += int64(n)
		done += n
	}
	return done, nil
}

func (b *espBuffer) Sync() error {
	var dirty []int64
	for start, p := range b.pages {
		if p.dirty {
			dirty = append(dirty, start)
		}
	}
	// Write file contents before the FAT and boot sector.
	slices.Sort(dirty)
	for _, start := range slices.Backward(dirty) {
		if _, err := b.partition.WriteAt(b.pages[start].data[:], start); err != nil {
			return err
		}
	}
	clear(b.pages)
	return b.partition.Sync()
}
