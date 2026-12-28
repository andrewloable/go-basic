package runtime

import (
	"syscall"
	"time"
	"unsafe"
)

// osErrorCodes holds the BASIC error numbers of Windows errors that ErrorCode does not
// find by their general kind. Package syscall has no names for them.
var osErrorCodes = map[syscall.Errno]int{
	17:             74, // ERROR_NOT_SAME_DEVICE: NAME to another drive
	19:             70, // ERROR_WRITE_PROTECT
	21:             71, // ERROR_NOT_READY: no disk in the drive
	32:             70, // ERROR_SHARING_VIOLATION
	33:             70, // ERROR_LOCK_VIOLATION
	39:             61, // ERROR_HANDLE_DISK_FULL
	112:            61, // ERROR_DISK_FULL
	123:            64, // ERROR_INVALID_NAME
	206:            64, // ERROR_FILENAME_EXCED_RANGE
	267:            76, // ERROR_DIRECTORY: CHDIR to a file
	syscall.EINVAL: 64, // CHR$(0) in the name
}

const anyCaseNames = true // KILL "*.BAK" also finds low.bak

var (
	procQueryPerformanceCounter   = kernel32.NewProc("QueryPerformanceCounter")
	procQueryPerformanceFrequency = kernel32.NewProc("QueryPerformanceFrequency")
)

// pollClock returns a time that only grows. The clock of package time moves in steps of up
// to 16 ms on Windows, too coarse to see whether a program computes between two calls.
func pollClock() time.Duration {
	var count, perSecond int64
	_, _, _ = procQueryPerformanceFrequency.Call(uintptr(unsafe.Pointer(&perSecond)))
	_, _, _ = procQueryPerformanceCounter.Call(uintptr(unsafe.Pointer(&count)))
	if perSecond == 0 {
		return time.Since(programStart)
	}
	const second = int64(time.Second)
	return time.Duration(count/perSecond*second + count%perSecond*second/perSecond)
}
