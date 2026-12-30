package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"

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
		return installer.List()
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
	return errors.New("Usage: multiboot list | install /dev/sdX | update /dev/sdX")
}

func confirm(path string) error {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer tty.Close()
	fmt.Fprintf(tty, "All data on %s will be erased. Type ERASE %s to confirm:\n", path, path)
	line, err := bufio.NewReader(tty).ReadString('\n')
	if err != nil || line != "ERASE "+path+"\n" {
		return errors.New("Cancelled.")
	}
	return nil
}
