package vm

import (
	"github.com/loabletech/go-basic/internal/ast"
	"github.com/loabletech/go-basic/internal/runtime"
)

// Built-ins for the statements MID$(...) = value, DELAY and SLEEP, and for LBOUND
// and UBOUND, which take an array. They are not in builtinMap. They count down from the end
// of the range, away from the IDs of the functions.
const (
	builtinMidSet     BuiltinID = 255 - iota // target, start, length, value -> new target
	builtinDelay                             // seconds ->
	builtinSleep                             // seconds ->
	builtinErase                             // the array of OpPushArray ->
	builtinBinaryPut                         // PUT$: file, string ->
	builtinBinaryGet                         // GET$: file, length -> string
	builtinFileSeek                          // SEEK: file, position ->
	builtinLBound                            // dimension -> bound of the last array argument
	builtinUBound                            // as builtinLBound
	builtinDataNumber                        // DATA item for a numeric variable -> the same, checked
	builtinOnIndex                           // n of ON n GOTO -> the same, checked
)

// compileMidOrDelay compiles a MidAssignStatement or a DelayStatement.
func (c *Compiler) compileMidOrDelay(stmt ast.Statement) {
	line := stmt.Pos().Line
	switch s := stmt.(type) {
	case *ast.DelayStatement:
		c.compileOptional(s.Seconds, 0, line)
		id := builtinDelay
		if s.IsSleep {
			id = builtinSleep
		}
		c.emit(OpBuiltin, int32(id), line)

	case *ast.MidAssignStatement:
		// OpStoreArray needs the indices of the target below the value.
		var ref fieldRef
		switch t := s.Target.(type) {
		case *ast.ArrayAccess:
			ref.indices = t.Indices
		case *ast.FieldAccessExpression:
			var ok bool
			if ref, ok = c.fieldRef(t); !ok {
				return // fieldRef has reported it
			}
		}
		for _, idx := range ref.indices {
			c.compileExpression(idx)
		}
		c.compileExpression(s.Target)
		c.compileExpression(s.Start)
		c.compileOptional(s.Length, -1, line)
		c.compileExpression(s.Value)
		c.emit(OpBuiltin, int32(builtinMidSet), line)

		switch t := s.Target.(type) {
		case *ast.ArrayAccess:
			c.emit(OpStoreArray, c.getVarIndex(t.Name+t.TypeSuffix), line)
		case *ast.Identifier:
			c.emit(OpStore, c.getVarIndex(t.Name+t.TypeSuffix), line)
		case *ast.FieldAccessExpression:
			c.emit(ref.op(OpStore, OpStoreArray), ref.idx, line)
		}
	}
}

// compileErase removes the dimensions of arrays.
func (c *Compiler) compileErase(s *ast.EraseStatement) {
	for _, name := range s.Names {
		c.emit(OpPushArray, c.getVarIndex(name), s.Pos().Line)
		c.emit(OpBuiltin, int32(builtinErase), s.Pos().Line)
	}
}

// compileOptional compiles expr, or the constant def if expr was left out.
func (c *Compiler) compileOptional(expr ast.Expression, def int64, line int) {
	if expr == nil {
		c.emit(OpPush, c.addConstant(IntVal(def)), line)
		return
	}
	c.compileExpression(expr)
}

func (vm *VM) execStatementBuiltin(id BuiltinID) (err error) {
	switch id {
	case builtinDelay:
		runtime.Delay(vm.pop().asFloat())
	case builtinLBound, builtinUBound:
		last := len(vm.arrayArgs) - 1
		arr := vm.arrayArgs[last]
		vm.arrayArgs = vm.arrayArgs[:last]
		d := vm.pop().toLong() - 1
		if d < 0 || d >= int64(len(arr.dims)) {
			return vm.runtimeError("subscript out of range")
		}
		bound := arr.lower[d]
		if id == builtinUBound {
			bound += arr.dims[d] - 1
		}
		vm.push(IntVal(int64(bound)))
	case builtinSleep:
		runtime.Sleep(vm.pop().asFloat())
	case builtinErase:
		last := len(vm.arrayArgs) - 1
		*vm.arrayArgs[last] = arrayValue{}
		vm.arrayArgs = vm.arrayArgs[:last]
	case builtinBinaryPut:
		data, num := vm.pop(), vm.pop()
		if err := vm.files.BinaryPutCur(int(num.asInt()), data.Str); err != nil {
			return vm.runtimeError("%s", err)
		}
	case builtinBinaryGet:
		size, num := vm.pop(), vm.pop()
		data, err := vm.files.BinaryGetCur(int(num.asInt()), int(size.asInt()))
		if err != nil {
			return vm.runtimeError("%s", err)
		}
		vm.push(StringVal(data))
	case builtinFileSeek:
		pos, num := vm.pop(), vm.pop()
		if err := vm.files.FileSeek(int(num.asInt()), pos.asInt()); err != nil {
			return vm.runtimeError("%s", err)
		}
	case builtinDataNumber: // Run reports the panics of these two
		if v := vm.peek(); v.Type == ValString {
			runtime.DataNumber(v.Str)
		}
	case builtinOnIndex:
		runtime.OnIndex(int(vm.peek().asInt()))
	case builtinMidSet:
		value, length, start, target := vm.pop(), vm.pop(), vm.pop(), vm.pop()
		// MidSet reports a bad position with a panic.
		defer func() {
			if e, ok := recover().(*runtime.BasicError); ok {
				err = vm.runtimeError("%s", e)
			}
		}()
		vm.push(StringVal(runtime.MidSet(target.Str, int(start.toLong()), int(length.toLong()), value.Str)))
	}
	return nil
}
