package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/sj14/multiboot/installer/internal/disk"
	"github.com/sj14/multiboot/installer/internal/installer"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 1 && args[0] == "list" {
		return disk.List()
	}
	if len(args) == 3 && args[0] == "install" && args[2] == "exfat" {
		args = args[:2]
	}
	if len(args) == 2 {
		switch args[0] {
		case "install":
			return installer.Install(args[1], confirm)
		case "update":
			return installer.Update(args[1])
		}
	}
	return errors.New("Usage: multiboot list | install DISK | update DISK")
}
