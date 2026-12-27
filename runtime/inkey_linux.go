package runtime

import "syscall"

const (
	ioctlGetTermios = syscall.TCGETS
	ioctlSetTermios = syscall.TCSETS
	noKey           = 0 // turns a key of the terminal off
)
