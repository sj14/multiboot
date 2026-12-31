//go:build windows

package disk

import "errors"

func Open(target Target, confirm func(string) error) (Device, error) {
	return nil, errors.New("installation is not enabled in this preview build")
}
