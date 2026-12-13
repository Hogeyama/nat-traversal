package relay

import "syscall"

func bindToDevice(fd int, name string) error {
	return syscall.BindToDevice(fd, name)
}
