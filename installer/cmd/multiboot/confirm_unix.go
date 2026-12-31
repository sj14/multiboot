//go:build linux || darwin

package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
)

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
