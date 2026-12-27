package vm

// ---------------------------------------------------------------------------
// Handlers for the opcodes that use the variables of the running procedure
// ---------------------------------------------------------------------------

func (vm *VM) execLocal(inst Instruction) error {
	if len(vm.callStack) == 0 || vm.callStack[len(vm.callStack)-1].locals == nil {
		// Only possible when a GOTO or GOSUB enters a SUB from outside.
		return vm.runtimeError("jump into a SUB or FUNCTION")
	}
	frame := &vm.callStack[len(vm.callStack)-1]

	switch inst.Op {
	case OpLoadLocal:
		name := vm.chunk.Constants[inst.Operand].Str
		v, ok := frame.load(name)
		if !ok {
			v = vm.chunk.zeroValue(inst.Operand)
		}
		vm.push(v)
	case OpStoreLocal:
		frame.store(vm.chunk.Constants[inst.Operand].Str, vm.pop())
	case OpLoadArrayLocal:
		return vm.execLoadArray(frame.arrays, inst)
	case OpStoreArrayLocal:
		return vm.execStoreArray(frame.arrays, inst)
	case OpDimArrayLocal:
		return vm.execDimArray(frame.arrays, inst)
	case OpPushArrayLocal:
		vm.pushArrayArg(frame.arrays, inst)
	case OpBindArray:
		last := len(vm.arrayArgs) - 1
		frame.arrays[vm.chunk.Constants[inst.Operand].Str] = vm.arrayArgs[last]
		vm.arrayArgs = vm.arrayArgs[:last]
	case OpStoreParam:
		v := vm.pop()
		if _, isRef := frame.refs[vm.chunk.Constants[inst.Operand].Str]; isRef {
			break // the variable has the value already
		}
		frame.locals[vm.chunk.Constants[inst.Operand].Str] = v
		frame.params = append(frame.params, paramValue{name: inst.Operand, val: v})
	case OpEnter:
		frame.LocalBase = vm.sp
	}
	return nil
}

// pushArrayArg passes an array by reference.  An array that was not used before
// gets its implicit bounds; if they are not known it is created empty, so that the
// callee can REDIM it.
func (vm *VM) pushArrayArg(arrays map[string]*arrayValue, inst Instruction) {
	name := vm.chunk.Constants[inst.Operand].Str
	arr := arrays[name]
	if arr == nil {
		arr = vm.implicitArray(arrays, inst.Operand)
	}
	if arr == nil {
		arr = &arrayValue{}
		arrays[name] = arr
	}
	vm.arrayArgs = append(vm.arrayArgs, arr)
}

func (vm *VM) execParamChanged(inst Instruction) {
	name := vm.chunk.Constants[inst.Operand].Str
	for _, p := range vm.lastFrame.params {
		if p.name == inst.Operand && vm.lastFrame.locals[name] != p.val {
			vm.push(TrueValue)
			return
		}
	}
	vm.push(FalseValue)
}
