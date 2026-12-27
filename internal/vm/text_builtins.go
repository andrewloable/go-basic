package vm

import (
	"bufio"
	"os"
	"strings"

	"github.com/loabletech/go-basic/internal/ast"
	"github.com/loabletech/go-basic/internal/runtime"
)

// ---------------------------------------------------------------------------
// INPUT$, the cursor position, USING after other PRINT items and STRING * n
// ---------------------------------------------------------------------------

// The IDs are between those of the functions and those in statement_builtins.go.
const (
	builtinInputChars BuiltinID = 200 + iota // n, file or keyboardFile -> string
	builtinPos                               // unused argument -> column
	builtinCsrlin                            // -> row
	builtinUsing                             // format, values, number of values -> string
	builtinFix                               // string, length -> string of that length
	builtinFixArray                          // length -> (the array of OpPushArray)
)

// keyboardFile is the file number of INPUT$ without one.
const keyboardFile = -1

// inputStay is set in the prompt operand of OpInput and OpInputFields for INPUT ;
// where the Enter key does not move the cursor.
const inputStay = 1 << 30

// compileUsing compiles a USING that follows other items of PRINT.
func (c *Compiler) compileUsing(args []ast.Expression, line int) {
	for _, arg := range args {
		c.compileExpression(arg)
	}
	c.emit(OpPush, c.addConstant(IntVal(int64(len(args)-1))), line)
	c.emit(OpBuiltin, int32(builtinUsing), line)
}

// declareFixed records the length of a STRING * n variable or array.
func (c *Compiler) declareFixed(idx int32, d ast.DimDecl) {
	if d.StringLength != nil {
		c.fixedLen[idx] = d.StringLength
	}
}

// fixedLength returns the length of a STRING * n variable. It is a constant, and
// is evaluated only here because its CONST must have been compiled.
func (c *Compiler) fixedLength(idx int32, line int) (int, bool) {
	expr, ok := c.fixedLen[idx]
	if !ok {
		return 0, false
	}
	n, known := c.chunk.FixedLens[idx]
	if !known {
		v, err := c.evalConstExpr("length&", expr) // &: rounded
		if err != nil {
			c.addError("length of a STRING * n at line %d: %s", line, err)
		}
		if c.chunk.FixedLens == nil {
			c.chunk.FixedLens = make(map[int32]int)
		}
		n = int(v.asInt())
		c.chunk.FixedLens[idx] = n
	}
	return n, true
}

// emitFix gives the string on the stack the length of the variable idx.
func (c *Compiler) emitFix(idx int32, line int) {
	if n, ok := c.fixedLength(idx, line); ok {
		c.emit(OpPush, c.addConstant(IntVal(int64(n))), line)
		c.emit(OpBuiltin, int32(builtinFix), line)
	}
}

// emitFixArray fills the elements of the array idx with blanks after its DIM.
func (c *Compiler) emitFixArray(idx int32, line int) {
	if n, ok := c.fixedLength(idx, line); ok {
		c.emit(OpPushArray, idx, line)
		c.emit(OpPush, c.addConstant(IntVal(int64(n))), line)
		c.emit(OpBuiltin, int32(builtinFixArray), line)
	}
}

func (vm *VM) execTextBuiltin(id BuiltinID) error {
	switch id {
	case builtinInputChars:
		num, n := int(vm.pop().toLong()), int(vm.pop().toLong())
		var text string
		var err error
		switch {
		case num != keyboardFile:
			text, err = vm.files.FileInputChars(n, num)
		case vm.usesConsole():
			text, err = runtime.InputChars(n)
		default:
			text, err = runtime.ReadChars(vm.reader(), n)
		}
		if err != nil {
			return vm.runtimeError("%s", runtime.ErrorMessage(runtime.ErrorCode(err)))
		}
		vm.push(StringVal(text))
	case builtinPos:
		vm.pop()
		vm.push(IntVal(int64(vm.out.Pos())))
	case builtinCsrlin:
		vm.push(IntVal(int64(vm.out.Row())))
	case builtinUsing:
		values := goValues(vm.popValues(int32(vm.pop().asInt())))
		vm.push(StringVal(runtime.PrintUsing(vm.pop().Str, values)))
	case builtinFix:
		n := int(vm.pop().asInt())
		vm.push(StringVal(runtime.FixStr(vm.pop().Str, n)))
	case builtinFixArray:
		n := int(vm.pop().asInt())
		last := len(vm.arrayArgs) - 1
		data := vm.arrayArgs[last].data
		vm.arrayArgs = vm.arrayArgs[:last]
		for i := range data {
			data[i] = StringVal(runtime.FixStr(data[i].Str, n))
		}
	}
	return nil
}

// usesConsole reports whether the program runs in a terminal or in the window, so
// that the runtime can wait for keys and move the cursor.
func (vm *VM) usesConsole() bool { return vm.input == nil && vm.out == runtime.Out }

// reader returns the source of INPUT without a console.
func (vm *VM) reader() *bufio.Reader {
	if vm.input == nil {
		vm.input = bufio.NewReader(os.Stdin)
	}
	return vm.input
}

// inputLine prints the prompt and reads one line without its line end.
func (vm *VM) inputLine(prompt string, stay bool) (string, error) {
	if vm.usesConsole() {
		if stay {
			return runtime.InputPromptStay(prompt)
		}
		return runtime.InputPrompt(prompt)
	}
	vm.printStr(prompt)
	line, err := vm.reader().ReadString('\n')
	if err != nil && line == "" {
		vm.out.Entered("", false)
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	vm.out.Entered(line, stay)
	return line, nil
}
