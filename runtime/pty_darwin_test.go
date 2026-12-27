package runtime

import (
	"bytes"
	"os"
	"syscall"
	"unsafe"
)

// openPty opens a pseudo-terminal: what is written to keyboard is typed on tty.
func openPty() (keyboard, tty *os.File, err error) {
	keyboard, err = os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, err
	}
	var name [128]byte
	for _, req := range []uintptr{syscall.TIOCPTYGRANT, syscall.TIOCPTYUNLK, syscall.TIOCPTYGNAME} {
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, keyboard.Fd(), req, uintptr(unsafe.Pointer(&name[0]))); errno != 0 {
			keyboard.Close()
			return nil, nil, errno
		}
	}
	tty, err = os.OpenFile(string(name[:bytes.IndexByte(name[:], 0)]), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		keyboard.Close()
	}
	return keyboard, tty, err
}
