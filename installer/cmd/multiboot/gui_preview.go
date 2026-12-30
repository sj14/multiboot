//go:build gui && (windows || darwin)

package main

import (
	"errors"

	"github.com/sj14/multiboot/installer/internal/disk"
)

func runHelper(disk.Target, string, string) error {
	return errors.New("disk access is not implemented in this preview build")
}
