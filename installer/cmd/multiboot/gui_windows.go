//go:build gui

package main

import (
	"github.com/sj14/multiboot/installer/internal/disk"
	"github.com/sj14/multiboot/installer/internal/installer"
)

func runHelper(target disk.Target, action, confirmation string) error {
	return installer.RunSelected(target, action, confirmation)
}
