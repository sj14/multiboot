package disk

import (
	"errors"
	"io"
	"math"
	"sync"
)

// Aligned adapts byte operations to whole logical sectors. The installer
// holds exclusive access; serialize partial writes sharing a sector.
func Aligned(s Storage) Storage {
	return &aligned{Storage: s}
}

type aligned struct {
	Storage
	mu sync.Mutex
}

func (a *aligned) ReadAt(buf []byte, off int64) (int, error) {
	return a.transfer(buf, off, false)
}

func (a *aligned) WriteAt(buf []byte, off int64) (int, error) {
	return a.transfer(buf, off, true)
}

func (a *aligned) transfer(buf []byte, off int64, write bool) (int, error) {
	if off < 0 || off > math.MaxInt64-int64(len(buf)) {
		return 0, errors.New("invalid disk offset")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	done := 0
	for len(buf) > 0 {
		skip := int(off % SectorSize)
		n := len(buf) / SectorSize * SectorSize
		if skip != 0 || n == 0 {
			// Preserve the bytes outside the requested range, including
			// the partition table following the 440-byte BIOS boot code.
			var block [SectorSize]byte
			start := off - int64(skip)
			count, err := a.Storage.ReadAt(block[:], start)
			if err != nil {
				return done, err
			}
			if count != SectorSize {
				return done, io.ErrUnexpectedEOF
			}
			n = min(len(buf), SectorSize-skip)
			if write {
				copy(block[skip:], buf[:n])
				count, err = a.Storage.WriteAt(block[:], start)
				if err != nil || count != SectorSize {
					if err == nil {
						err = io.ErrShortWrite
					}
					return done + max(0, min(count-skip, n)), err
				}
			} else {
				copy(buf[:n], block[skip:])
			}
		} else {
			transfer := a.Storage.ReadAt
			short := io.ErrUnexpectedEOF
			if write {
				transfer = a.Storage.WriteAt
				short = io.ErrShortWrite
			}
			count, err := transfer(buf[:n], off)
			if err != nil {
				return done + count, err
			}
			if count != n {
				return done + count, short
			}
		}
		done += n
		off += int64(n)
		buf = buf[n:]
	}
	return done, nil
}
