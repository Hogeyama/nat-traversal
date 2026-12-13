//go:build !linux

package relay

import "errors"

func bindToDevice(int, string) error {
	return errors.New("binding to an interface is only supported on Linux")
}
