package runtime

import (
	"cmp"
	"errors"
	goruntime "runtime"
	"slices"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------------------
// Faults: errors raised by expressions and statements
// ---------------------------------------------------------------------------

// Raise raises the BASIC error with the number code. It stays a call, so that the
// functions that use it are short enough to be inlined.
//
//go:noinline
func Raise(code int) { panic(newError(validCode(code))) }

// Div is the BASIC operator /.
func Div(a, b float64) float64 {
	if b == 0 {
		Raise(11)
	}
	return a / b
}

// NextData returns the DATA value at position idx for READ. The program moves
// the position when it has stored the value.
func NextData(pool []interface{}, idx int) interface{} {
	if idx >= len(pool) {
		Raise(4)
	}
	return pool[idx]
}

// DataItem is a number in DATA with a text that differs from the one of Go, such as
// 007. READ gives the text to a string variable.
type DataItem struct {
	Text  string
	Value float64
}

func (d DataItem) String() string { return d.Text }

// QuotedItem is a DATA item in quotes. READ with a numeric variable does not accept it.
type QuotedItem string

// DataNumber converts a DATA value for READ with a numeric variable. An empty
// item is 0, and a text that is not a number a Syntax error.
func DataNumber(item any) float64 {
	switch n := item.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case DataItem:
		return n.Value
	}
	text, ok := item.(string)
	if !ok {
		Raise(2)
	}
	s := strings.TrimSpace(text)
	if _, err := strconv.ParseFloat(strings.Replace(strings.ToUpper(s), "D", "E", 1), 64); errors.Is(err, strconv.ErrRange) {
		Raise(6)
	}
	if !isInputNumber(s) {
		Raise(2)
	}
	return Val(s)
}

// OnIndex checks the value of ON n GOTO and ON n GOSUB.
func OnIndex(n int) int {
	if n < 0 || n > 255 {
		Raise(5)
	}
	return n
}

// NotNegative checks an argument for which the runtime uses -1 as "left out".
func NotNegative(n int) int {
	if n < 0 {
		Raise(5)
	}
	return n
}

// asBasicError returns the BASIC error for a recovered panic value, or nil if
// it is not one. Array accesses and integer divisions are plain Go code, so
// their faults arrive as Go runtime errors. Every error comes here before the
// program does anything else, so this is the place to show what an interrupted
// PRINT has printed.
func asBasicError(r any) *BasicError {
	Out.Show()
	switch e := r.(type) {
	case *BasicError:
		return e
	case goruntime.Error:
		text := e.Error()
		switch {
		case strings.Contains(text, "out of range"): // index, slice bounds, size in DIM
			return newError(9)
		case strings.Contains(text, "divide by zero"):
			return newError(11)
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// ON ERROR GOTO / RESUME
// ---------------------------------------------------------------------------

// Results of a handler closure. A positive result is the number of the label in
// RESUME label.
const (
	ResumeNext   = 0
	ResumeRetry  = -1 // RESUME
	ResumeReturn = -2 // the handler ended with the RETURN of the failing subroutine
)

// resumeJump is the panic value that unwinds the Go stack to the innermost Trap,
// Gosub or RunResumable that can carry out this result of a handler.
type resumeJump int

// handlerResult is the panic value of a RESUME in a subroutine or procedure that
// the handler has called. It unwinds the Go stack to the handler.
type handlerResult int

// Trap runs one BASIC statement. If it fails and a handler is active, Trap
// calls the handler and does what it asks for. targets are the results that the
// caller can carry out itself: Trap returns them, or ResumeNext. For any other
// result it unwinds to a caller that can. The result can also come from a Trap
// inside stmt, in a procedure that stmt calls.
func (es *ErrorState) Trap(stmt func(), targets ...int) int {
	for {
		err, action := es.catch(stmt)
		if err != nil {
			action = es.handle(err)
		}
		switch {
		case action == ResumeRetry:
		case action == ResumeNext || slices.Contains(targets, action):
			return action
		case action == ResumeReturn && es.depth == 0: // no GOSUB is active
			es.HandlerActive = false
			Raise(3)
		default:
			panic(resumeJump(action))
		}
	}
}

// catch runs stmt and returns its error, or the result of a handler that a Trap
// inside stmt could not carry out. Without an active handler the panic of an
// error goes on, and the error is fatal.
func (es *ErrorState) catch(stmt func()) (err *BasicError, action int) {
	es.depth++
	done := false
	defer func() {
		es.depth--
		if done {
			return
		}
		r := recover()
		if jump, ok := r.(resumeJump); ok {
			action = int(jump)
			return
		}
		if es.HandlerActive {
			err = asBasicError(r)
		}
		if err == nil && r != nil {
			panic(r)
		}
	}()
	stmt()
	done = true
	return nil, ResumeNext
}

// Gosub calls sub, the closure of a GOSUB target. If an error in it ends with
// RESUME label, and the label is one of targets, Gosub returns its number. That
// keeps the subroutine of the caller active.
func Gosub(sub func(), targets ...int) (next int) {
	defer func() {
		r := recover()
		if jump, ok := r.(resumeJump); ok && slices.Contains(targets, int(jump)) {
			next = int(jump)
		} else if r != nil {
			panic(r)
		}
	}()
	sub()
	return ResumeNext
}

// handle calls the handler for err. An error inside the handler, before RESUME,
// is fatal: it must not call the handler again, because that could loop forever.
func (es *ErrorState) handle(err *BasicError) (action int) {
	if es.LastError != nil {
		es.HandlerActive = false
		panic(err)
	}
	es.LastError = err
	es.LastERR = err.Code
	es.LastERL = cmp.Or(err.Line, es.Line)
	defer func(line int) {
		es.Line = line // the lines of the handler do not count after RESUME
		switch r := recover().(type) {
		case nil:
		case handlerResult:
			action = int(r)
		default:
			panic(r)
		}
	}(es.Line)
	return es.handler()
}

// Resume is a RESUME statement outside of the closure of a handler. action is
// what it asks for. It is an error if no handler is running.
func (es *ErrorState) Resume(action int) {
	if es.LastError == nil {
		Raise(20)
	}
	es.ClearError()
	panic(handlerResult(action))
}

// RunResumable runs the statements of the main program. start is 0, or the
// number of the label where a RESUME label continues. It is needed for errors
// in a SUB, FUNCTION or subroutine, from which a Go goto cannot reach the label.
func RunResumable(body func(start int)) {
	run := func(start int) (next int) {
		defer func() {
			r := recover()
			if jump, ok := r.(resumeJump); ok {
				next = int(jump)
			} else if r != nil {
				panic(r)
			}
		}()
		body(start)
		return 0
	}
	for next := run(0); next != 0; {
		next = run(next)
	}
}
