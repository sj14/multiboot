//go:build windows || darwin

package main

import "errors"

func confirm(path string) error {
	return errors.New("installation is not enabled in this preview build")
}
