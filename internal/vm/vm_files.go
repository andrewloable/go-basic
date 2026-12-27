package vm

import (
	"math"
	"strings"

	"github.com/andrewloable/go-basic/runtime"
)

// ---------------------------------------------------------------------------
// Handlers for typed stores, INPUT, PRINT USING and files
// ---------------------------------------------------------------------------

// execConvert converts the top of the stack for a variable with type suffix t.
func (vm *VM) execConvert(t byte) error {
	v := vm.pop()
	if (v.Type == ValString) != (t == '$') {
		return vm.basicError(errTypeMismatch)
	}
	vm.push(convertNumber(v, t))
	return nil
}

// convertNumber converts a number to the type t. It returns a string as it is.
func convertNumber(v Value, t byte) Value {
	switch t {
	case '%':
		return IntVal(int64(runtime.ToInt16(v.asFloat())))
	case '&':
		return IntVal(int64(runtime.ToInt32(v.asFloat())))
	case '!', '#':
		return FloatVal(runtime.ToDouble(v.asFloat())) // a product of integers would overflow
	}
	return v
}

// parseValue converts a DATA item or an input field to a string or a number.
func parseValue(v Value, isStr bool) Value {
	if isStr {
		if v.Type == ValString {
			return v
		}
		return StringVal(strings.TrimSpace(v.asString()))
	}
	if v.Type != ValString {
		return v
	}
	f := runtime.Val(strings.TrimSpace(v.Str))
	if isWholeNumber(f) && math.Abs(f) < 1<<53 {
		return IntVal(int64(f))
	}
	return FloatVal(f)
}

// ---------------------------------------------------------------------------
// Keyboard
// ---------------------------------------------------------------------------

// readLine prints the prompt with constant index prompt (-1 for none) and reads one
// line without its line end.
func (vm *VM) readLine(prompt int32) (string, error) {
	text, stay := "", false
	if prompt >= 0 {
		stay = prompt&inputStay != 0
		text = vm.chunk.Constants[prompt&^inputStay].Str
	}
	line, err := vm.inputLine(text, stay)
	if err != nil {
		return "", vm.fault(err)
	}
	return line, nil
}

// readFields reads a line for INPUT.  types has a '$' or a '#' for each variable.
// The question is repeated when the line does not fit.
func (vm *VM) readFields(prompt int32, types string) error {
	for {
		line, err := vm.readLine(prompt)
		if err != nil {
			return err
		}
		if values, ok := splitInput(line, types); ok {
			// In front of the rest: an array index can call a function with INPUT.
			vm.inputFields = append(values, vm.inputFields...)
			return nil
		}
		if prompt >= 0 && prompt&inputStay != 0 {
			vm.out.Newline()
		}
		vm.printStr("?Redo from start\n")
	}
}

// splitInput converts the fields of runtime.SplitInput to values.
func splitInput(line, types string) ([]Value, bool) {
	fields, ok := runtime.SplitInput(line, types)
	if !ok {
		return nil, false
	}
	values := make([]Value, len(fields))
	for i, f := range fields {
		values[i] = parseValue(StringVal(f), types[i] == '$')
	}
	return values, true
}

// ---------------------------------------------------------------------------
// PRINT USING and files
// ---------------------------------------------------------------------------

// popValues pops n values and returns them in the order in which they were pushed.
func (vm *VM) popValues(n int32) []Value {
	values := make([]Value, n)
	for i := len(values) - 1; i >= 0; i-- {
		values[i] = vm.pop()
	}
	return values
}

// goValues converts values for the variadic functions of the runtime.
func goValues(values []Value) []interface{} {
	out := make([]interface{}, len(values))
	for i, v := range values {
		switch v.Type {
		case ValInt:
			out[i] = v.Int
		case ValFloat:
			out[i] = runtime.ToDouble(v.Float)
		default:
			out[i] = v.Str
		}
	}
	return out
}

// printables converts values for WRITE.
func printables(values []Value) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v.printable()
	}
	return out
}

func (vm *VM) execIO(inst Instruction) error {
	var err error
	switch inst.Op {
	case OpInputFields:
		return vm.readFields(inst.Operand, vm.pop().Str)

	case OpInputField:
		vm.push(vm.inputFields[0])
		vm.inputFields = vm.inputFields[1:]

	case OpPrintUsing:
		values := goValues(vm.popValues(inst.Operand))
		vm.printStr(runtime.PrintUsing(vm.pop().Str, values))

	case OpOpen:
		recLen := int(vm.pop().toLong())
		num := int(vm.pop().toLong())
		err = vm.files.FileOpen(num, vm.pop().Str, runtime.FileMode(inst.Operand), recLen)

	case OpClose:
		if inst.Operand < 0 {
			err = vm.files.FileCloseAll()
			break
		}
		num := int(vm.pop().toLong())
		if _, notOpen := vm.files.Lof(num); notOpen != nil {
			break // CLOSE of a file that is not open has no effect
		}
		err = vm.files.FileClose(num)

	case OpFilePrint:
		layout := vm.pop().Str
		values := vm.popValues(inst.Operand)
		var p *runtime.Printer
		if p, err = vm.files.Printer(int(vm.pop().toLong())); err != nil {
			break
		}
		if layout[0] == 'U' {
			p.Item(runtime.PrintUsing(values[0].Str, goValues(values[1:])))
		} else {
			for i, v := range values {
				printItem(p, layout[1+2*i], v)
				if layout[2+2*i] == ',' {
					p.Comma()
				}
			}
		}
		if layout[len(layout)-1] == '\n' {
			p.Newline()
		}
		err = p.Flush()

	case OpWrite:
		vm.out.Write(printables(vm.popValues(inst.Operand))...)

	case OpFileWrite:
		values := printables(vm.popValues(inst.Operand))
		err = vm.files.FileWrite(int(vm.pop().toLong()), values...)

	case OpFileInput:
		num := int(vm.pop().toLong())
		eof, eofErr := vm.files.Eof(num)
		if eofErr != nil {
			return vm.fault(eofErr)
		}
		if eof {
			return vm.basicError(errInputPastEnd)
		}
		var text string
		switch inst.Operand {
		case 1:
			text, err = vm.files.FileLineInput(num)
		case 2:
			text, err = vm.files.FileInputNumber(num)
		default:
			text, err = vm.files.FileInput(num)
		}
		vm.push(StringVal(text))
	}
	if err != nil {
		return vm.fault(err)
	}
	return nil
}
