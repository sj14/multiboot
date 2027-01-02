//go:build !gui

package main

import "errors"

const withGUI = false

func runGUI() error {
	return errors.New("this CLI-only build has no graphical interface")
}
