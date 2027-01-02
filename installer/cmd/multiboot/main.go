package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/sj14/multiboot/installer/internal/disk"
	"github.com/sj14/multiboot/installer/internal/installer"
)

var version = "dev"

func usage() string {
	s := "Usage: multiboot list | install DISK | update DISK | --help | --version"
	if withGUI {
		s += "\n       multiboot gui"
	}
	return s
}

func graphicalSession() bool {
	if os.Geteuid() == 0 {
		return false
	}
	return runtime.GOOS != "linux" || os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		if withGUI && graphicalSession() {
			return runGUI()
		}
		fmt.Println(usage())
		return nil
	}
	if len(args) == 1 {
		switch args[0] {
		case "--help", "-h":
			fmt.Println(usage())
			return nil
		case "--version":
			fmt.Println("Multiboot", version)
			return nil
		case "gui":
			return runGUI()
		case "list":
			return disk.List()
		}
	}
	if withGUI && len(args) == 5 && args[0] == "internal-apply" {
		target := disk.Target{Path: args[2], Sequence: args[3]}
		return installer.RunSelected(target, args[1], args[4])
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
	return errors.New(usage())
}

func confirm(path string) error {
	fmt.Fprintf(os.Stderr, "All data on %s will be erased. Type \"ERASE %s\" to confirm:\n", path, path)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	line = strings.TrimSuffix(line, "\n")
	line = strings.TrimSuffix(line, "\r")
	if err != nil || line != "ERASE "+path {
		return errors.New("Cancelled.")
	}
	return nil
}
