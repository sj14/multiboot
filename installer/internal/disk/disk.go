// Package disk provides exclusive access to removable installation targets.
package disk

import "io"

const SectorSize = 512

// Target binds a GUI selection to one insertion of a removable drive.
// CLI callers leave Sequence empty and confirm after identification.
type Target struct {
	Path, Sequence string
}

type Drive struct {
	Target
	Model, Serial string
	Bytes         uint64
	Unavailable   string
}

type Storage interface {
	io.ReaderAt
	io.WriterAt
	Sync() error
}

// Extent is a partition's absolute byte range on the disk.
type Extent struct {
	Start, Size int64
}

type Device interface {
	Storage
	io.Closer
	Size() int64
	CheckPartitions(expected []Extent) error
	Refresh() error
}
