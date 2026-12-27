package runtime

import "syscall"

const (
	ioctlGetTermios = syscall.TIOCGETA
	ioctlSetTermios = syscall.TIOCSETA
	noKey           = 0xff // turns a key of the terminal off
)
