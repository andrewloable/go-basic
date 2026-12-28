// errors.go — Structured error handling for the BASIC runtime.
//
// # Compiler Design Note: BASIC's Error Handling Model
//
// Turbo BASIC's error handling is fundamentally different from Go's:
//
//	ON ERROR GOTO label  — install a global error handler; all subsequent
//	                       runtime errors jump to 'label' instead of aborting.
//	ERR                  — integer variable holding the last error code.
//	ERL                  — integer variable holding the line number of the error.
//	RESUME               — after handling, jump back to the statement that failed.
//	RESUME NEXT          — after handling, continue at the statement after the error.
//	RESUME label         — after handling, jump to a specific label.
//	ERROR n              — manually raise error n (like Go's panic).
//
// This is a non-local control flow mechanism similar to setjmp/longjmp in C or
// try/catch in Java — but BASIC's version is global (only one handler at a time)
// and is not scoped to a call stack frame.
//
// # Implementation Strategy
//
// Go has no setjmp, so the generated code turns every ON ERROR GOTO target into
// a closure, as it does for a GOSUB target. In a program with ON ERROR GOTO,
// each statement that can fail runs inside Trap. A fault is a Go panic with a
// *BasicError. Trap recovers it and calls the handler closure, which returns
// what the RESUME statement asked for: continue, retry, or jump to a label.
//
// Without an active handler the panic reaches RunMain, which prints the message
// and ends the program with exit code 1.
//
// # Error Code Table
//
// BASIC errors are identified by numeric codes (ERR = 5 means "Illegal function
// call"). The table below maps codes to human-readable messages. These codes are
// standardised across Microsoft BASIC dialects.

package runtime

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"syscall"
)

// basicErrorMessages maps standard BASIC error codes to their messages.
var basicErrorMessages = map[int]string{
	1:  "NEXT without FOR",
	2:  "Syntax error",
	3:  "RETURN without GOSUB",
	4:  "Out of DATA",
	5:  "Illegal function call",
	6:  "Overflow",
	7:  "Out of memory",
	9:  "Subscript out of range",
	10: "Array already DIMensioned",
	11: "Division by zero",
	13: "Type mismatch",
	14: "Out of string space",
	20: "RESUME without error",
	24: "Device timeout",
	25: "Device fault",
	27: "Out of paper",
	50: "FIELD overflow",
	52: "Bad file number",
	53: "File not found",
	54: "Bad file mode",
	55: "File already open",
	57: "Device I/O error",
	58: "File already exists",
	59: "Bad record length",
	61: "Disk full",
	62: "Input past end of file",
	63: "Bad record number",
	64: "Bad filename",
	67: "Too many files",
	68: "Device unavailable",
	70: "Permission denied",
	71: "Disk not ready",
	72: "Disk media error",
	74: "Rename across disks",
	75: "Path/File access error",
	76: "Path not found",
}

// BasicError represents a Turbo BASIC runtime error with its numeric code,
// human-readable message, and the source line number where it occurred.
//
// This struct satisfies Go's error interface so it can be used in standard
// Go error-handling patterns (errors.Is, fmt.Errorf wrapping, etc.) while
// also carrying the BASIC-specific fields that ERR and ERL expose to programs.
type BasicError struct {
	Code    int    // ERR - error code visible to BASIC programs via the ERR variable
	Message string // human-readable description of the error
	Line    int    // ERL - the BASIC source line number where the error occurred
}

// Error implements the error interface.
func (e *BasicError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("Error %d: %s in line %d", e.Code, e.Message, e.Line)
	}
	return fmt.Sprintf("Error %d: %s", e.Code, e.Message)
}

// newError returns a BasicError with the standard message for code.
func newError(code int) *BasicError {
	return &BasicError{Code: code, Message: ErrorMessage(code)}
}

// validCode returns code, the argument of an ERROR statement, or 5 (Illegal
// function call) if it is not from 1 to 255.
func validCode(code int) int {
	if code < 1 || code > 255 {
		return 5
	}
	return code
}

// ErrorCode returns the BASIC error number for an error of a file operation.
func ErrorCode(err error) int {
	var be *BasicError
	var errno syscall.Errno
	switch {
	case errors.As(err, &be):
		return be.Code
	case errors.Is(err, fs.ErrNotExist):
		return 53
	case errors.Is(err, fs.ErrExist):
		return 58
	case errors.Is(err, fs.ErrPermission):
		return 70
	case errors.Is(err, io.EOF):
		return 62
	case errors.As(err, &errno) && osErrorCodes[errno] != 0:
		return osErrorCodes[errno]
	}
	return 57
}

// Must returns v, the result of a function in a BASIC expression, or raises the
// error.
func Must[T any](v T, err error) T {
	if err != nil {
		panic(newError(ErrorCode(err)))
	}
	return v
}

// PathError converts the error of an operation on a directory (MKDIR, CHDIR,
// RMDIR, or the directory of a new file). A missing name is "Path not found"
// there, and an existing or non-empty directory is an access error.
func PathError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return newError(76)
	case errors.Is(err, fs.ErrExist):
		return newError(75)
	}
	return err
}

// ErrorState holds the mutable global state that BASIC's error handling model
// requires. There is exactly one ErrorState per generated program, created at
// startup and passed (via pointer) to every generated function that can raise
// an error.
//
// Fields mirror the BASIC programmer's view:
//   - HandlerActive / HandlerLabel / handler — set by "ON ERROR GOTO label".
//   - LastError / LastERR / LastERL — readable via the ERR and ERL variables.
type ErrorState struct {
	HandlerActive bool        // true when ON ERROR GOTO has been executed
	HandlerLabel  string      // the label to jump to on error
	LastError     *BasicError // the most recently triggered error (nil if none)
	LastERL       int         // line number of the last error (BASIC's ERL)
	LastERR       int         // error code of the last error (BASIC's ERR)
	Line          int         // last line number passed; set only in programs that use ERL
	depth         int         // number of Trap calls whose statement is running
	handler       func() int  // the closure for HandlerLabel; see Trap
}

// NewErrorState creates a fresh error state.
func NewErrorState() *ErrorState {
	return &ErrorState{}
}

// TriggerError creates a BasicError, records it in the ErrorState, and either
// returns it (when a handler is active) or panics (when no handler is set).
//
// Programs without ON ERROR GOTO raise their errors with it; the others use
// Raise inside Trap.
func (es *ErrorState) TriggerError(code int, line int) *BasicError {
	code = validCode(code)
	msg := ErrorMessage(code)
	err := &BasicError{
		Code:    code,
		Message: msg,
		Line:    line,
	}
	es.LastError = err
	es.LastERR = code
	es.LastERL = line

	if es.HandlerActive {
		return err
	}
	// No handler active: unhandled error, panic.
	panic(err)
}

// SetHandler sets the ON ERROR GOTO target and its closure. Pass "" and nil to
// disable trapping (ON ERROR GOTO 0). Inside a handler, that makes the error
// that is being handled fatal, as in BASIC.
func (es *ErrorState) SetHandler(label string, handler func() int) {
	es.HandlerActive = label != ""
	es.HandlerLabel = label
	es.handler = handler
	if label == "" && es.LastError != nil {
		panic(es.LastError)
	}
}

// Err returns the last error code (BASIC's ERR).
func (es *ErrorState) Err() int {
	return es.LastERR
}

// Erl returns the line of the last error (BASIC's ERL).
func (es *ErrorState) Erl() int {
	return es.LastERL
}

// ClearError clears the error state (after RESUME).
func (es *ErrorState) ClearError() {
	es.LastError = nil
	es.LastERR = 0
	es.LastERL = 0
}

// ErrorMessage returns the BASIC error message for a code.
// Returns "Unknown error" for unrecognized codes.
func ErrorMessage(code int) string {
	if msg, ok := basicErrorMessages[code]; ok {
		return msg
	}
	return fmt.Sprintf("Unknown error %d", code)
}
