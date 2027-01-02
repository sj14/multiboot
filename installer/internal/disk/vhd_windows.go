//go:build vhdtest

package disk

import (
	"encoding/binary"
	"errors"
	"strings"
)

// Only built into the integration test. Even here, never accept physical media.
func OpenTestVHD(path string, update bool) (Device, error) {
	d, err := openTarget(Target{Path: path}, nil, func(desc []byte) bool {
		const busTypeFileBackedVirtual = 15
		return binary.LittleEndian.Uint32(desc[28:]) == busTypeFileBackedVirtual
	})
	if err != nil {
		return nil, err
	}
	if d.Size() != 1<<30 {
		d.Close()
		return nil, errors.New("wrong test VHD size")
	}
	if update {
		if len(d.locks) == 0 {
			d.Close()
			return nil, errors.New("expected at least one locked volume")
		}
	} else {
		var sector [SectorSize]byte
		_, err := d.ReadAt(sector[:], 0)
		if err != nil || !strings.HasPrefix(string(sector[:]), "disktrove-disposable-vhd") || len(d.parts) != 0 {
			d.Close()
			return nil, errors.New("expected an empty marked test VHD")
		}
	}
	return d, nil
}
