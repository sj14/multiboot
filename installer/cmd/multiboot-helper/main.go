// The GUI launches this small, non-graphical entry point through polkit.
package main

import (
	"fmt"
	"os"

	"github.com/sj14/multiboot/installer/internal/disk"
	"github.com/sj14/multiboot/installer/internal/installer"
)

func main() {
	if len(os.Args) != 5 {
		fmt.Fprintln(os.Stderr, "expected operation, device, sequence and confirmation")
		os.Exit(2)
	}
	target := disk.Target{Path: os.Args[2], Sequence: os.Args[3]}
	if err := installer.RunSelected(target, os.Args[1], os.Args[4]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
