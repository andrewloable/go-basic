package runtime

import (
	"fmt"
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
	var unlock, number int32
	for req, arg := range map[uintptr]*int32{syscall.TIOCSPTLCK: &unlock, syscall.TIOCGPTN: &number} {
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, keyboard.Fd(), req, uintptr(unsafe.Pointer(arg))); errno != 0 {
			keyboard.Close()
			return nil, nil, errno
		}
	}
	tty, err = os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		keyboard.Close()
	}
	return keyboard, tty, err
}
