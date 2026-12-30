package disk

import "errors"

var errUnsupported = errors.New("Windows disk access is not implemented in this preview build")

func List() error { return errUnsupported }

func Open(path string, confirm func(string) error) (Device, error) {
	return nil, errUnsupported
}
