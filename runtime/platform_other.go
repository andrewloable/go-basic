//go:build !windows

package runtime

import (
	goruntime "runtime"
	"syscall"
	"time"
)

// osErrorCodes holds the BASIC error numbers of system errors that ErrorCode does not find
// by their general kind.
var osErrorCodes = map[syscall.Errno]int{
	syscall.ENOTDIR:      76,
	syscall.ENOSPC:       61,
	syscall.EDQUOT:       61,
	syscall.EXDEV:        74, // NAME to another disk
	syscall.EROFS:        70,
	syscall.ETXTBSY:      70, // the file of a running program
	syscall.ENAMETOOLONG: 64,
	syscall.EINVAL:       64, // CHR$(0) in the name
	syscall.EILSEQ:       64, // a name that macOS does not accept
}

const anyCaseNames = goruntime.GOOS == "darwin" // KILL "*.BAK" also finds low.bak

// pollClock returns a time that only grows.
func pollClock() time.Duration { return time.Since(programStart) }
