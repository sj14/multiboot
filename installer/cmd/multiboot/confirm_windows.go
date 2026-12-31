package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
)

func confirm(path string) error {
	in, err := os.Open("CONIN$")
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer out.Close()
	fmt.Fprintf(out, "All data on %s will be erased. Type ERASE %s to confirm:\n", path, path)
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil || line != "ERASE "+path+"\r\n" {
		return errors.New("Cancelled.")
	}
	return nil
}
