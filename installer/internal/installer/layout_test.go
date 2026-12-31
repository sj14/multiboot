package installer

import (
	"bytes"
	"os"
	"testing"
)

func TestESPBuffer(t *testing.T) {
	p := testDisk(t).esp
	b := &espBuffer{partition: p, pages: make(map[int64]*espPage)}
	off := int64(pageSize - 2)
	data := []byte("cross-page")
	if _, err := b.WriteAt(data, off); err != nil {
		t.Fatal(err)
	}
	if _, err := b.WriteAt(data, p.size-1); err == nil {
		t.Fatal("accepted out-of-bounds write")
	}
	check := func(r partition, want []byte) {
		t.Helper()
		got := make([]byte, len(want))
		if _, err := r.ReadAt(got, off); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("read %q, want %q: %v", got, want, err)
		}
	}
	check(p, make([]byte, len(data)))
	if err := b.Sync(); err != nil {
		t.Fatal(err)
	}
	check(p, data)
	if _, err := p.WriteAt([]byte("X"), off); err != nil {
		t.Fatal(err)
	}
	check(partition{b, 0, b.size}, []byte("Xross-page"))
}

func testDisk(t *testing.T) layout {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "disk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	if err := f.Truncate(1 << 30); err != nil {
		t.Fatal(err)
	}
	l, err := newLayout(f, 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestPartitionBounds(t *testing.T) {
	l := testDisk(t)
	for _, p := range []partition{l.bios, l.esp, l.data} {
		for _, offset := range []int64{-1, p.size - 1, p.size, 1<<63 - 1} {
			if n, err := p.WriteAt([]byte{1, 2}, offset); n != 0 || err == nil {
				t.Fatalf("accepted out-of-bounds write at %d", offset)
			}
		}
	}
}

func TestLegacyESP(t *testing.T) {
	l := testDisk(t)
	if l.esp.size != 128<<20 {
		t.Fatal("expected a 128 MiB ESP on new drives")
	}
	old := l
	old.esp.size = 256 << 20
	old.data.start += 128 << 20
	old.data.size -= 128 << 20
	if err := old.writeGPT(); err != nil {
		t.Fatal(err)
	}
	if err := l.verifyGPT(); err != nil {
		t.Fatal(err)
	}
	if l.esp != old.esp || l.data != old.data {
		t.Fatal("legacy partition boundaries changed")
	}
}

func TestEmbeddedInstallAndUpdate(t *testing.T) {
	if len(espImage) == 0 {
		t.Skip("requires Nix boot assets")
	}
	if err := validateAssets(); err != nil {
		t.Fatal(err)
	}
	l := testDisk(t)
	if err := l.format(); err != nil {
		t.Fatal(err)
	}
	for _, update := range []bool{false, true} {
		if err := l.verifyGPT(); err != nil {
			t.Fatal(err)
		}
		if err := l.checkVolumes(update); err != nil {
			t.Fatal(err)
		}
		if err := l.writeBoot(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBothGPTCopiesRequired(t *testing.T) {
	l := testDisk(t)
	if err := l.writeGPT(); err != nil {
		t.Fatal(err)
	}
	if err := l.verifyGPT(); err != nil {
		t.Fatal(err)
	}
	for _, offset := range []int64{450, sector, 2 * sector, l.disk.size - 33*sector, l.disk.size - sector} {
		b := make([]byte, 1)
		if _, err := l.disk.ReadAt(b, offset); err != nil {
			t.Fatal(err)
		}
		if _, err := l.disk.WriteAt([]byte{b[0] ^ 1}, offset); err != nil {
			t.Fatal(err)
		}
		if err := l.verifyGPT(); err == nil {
			t.Fatalf("accepted corruption at %d", offset)
		}
		if _, err := l.disk.WriteAt(b, offset); err != nil {
			t.Fatal(err)
		}
	}
}
