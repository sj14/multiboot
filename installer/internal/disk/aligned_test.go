package disk

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

type sectorDisk struct {
	data     []byte
	failRead bool
}

func (d *sectorDisk) ReadAt(buf []byte, off int64) (int, error) {
	if d.failRead || off%SectorSize != 0 || len(buf)%SectorSize != 0 {
		return 0, errors.New("invalid sector read")
	}
	return bytes.NewReader(d.data).ReadAt(buf, off)
}

func (d *sectorDisk) WriteAt(buf []byte, off int64) (int, error) {
	if off%SectorSize != 0 || len(buf)%SectorSize != 0 {
		return 0, errors.New("invalid sector write")
	}
	if off+int64(len(buf)) > int64(len(d.data)) {
		return 0, io.ErrShortWrite
	}
	return copy(d.data[off:], buf), nil
}

func (d *sectorDisk) Sync() error { return nil }

func TestAligned(t *testing.T) {
	for _, tc := range []struct{ off, size int }{
		{0, 440}, {511, 2}, {0, 512}, {13, 1400}, {512, 513}, {2047, 1}, {2048, 0},
	} {
		raw := &sectorDisk{data: bytes.Repeat([]byte{0xac}, 2048)}
		dev := Aligned(raw)
		want := bytes.Clone(raw.data)
		data := bytes.Repeat([]byte{0x42}, tc.size)
		copy(want[tc.off:], data)
		if n, err := dev.WriteAt(data, int64(tc.off)); err != nil || n != tc.size || !bytes.Equal(raw.data, want) {
			t.Fatalf("write %+v: n=%d err=%v", tc, n, err)
		}
		got := make([]byte, tc.size)
		if n, err := dev.ReadAt(got, int64(tc.off)); err != nil || n != tc.size || !bytes.Equal(got, data) {
			t.Fatalf("read %+v: n=%d err=%v", tc, n, err)
		}
	}
}

func TestFailedSectorReadPreventsWrite(t *testing.T) {
	before := bytes.Repeat([]byte{0xac}, SectorSize)
	raw := &sectorDisk{data: bytes.Clone(before), failRead: true}
	if n, err := Aligned(raw).WriteAt(make([]byte, 440), 0); err == nil || n != 0 || !bytes.Equal(raw.data, before) {
		t.Fatal("partial sector write must fail without modifying the disk")
	}
}
