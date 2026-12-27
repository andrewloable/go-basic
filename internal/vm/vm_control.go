package vm

import "github.com/loabletech/go-basic/internal/runtime"

// ---------------------------------------------------------------------------
// Variable / array opcode handlers
// ---------------------------------------------------------------------------

func (vm *VM) execLoad(inst Instruction) error {
	name := vm.chunk.Constants[inst.Operand].Str
	v, ok := vm.globals[name]
	if !ok {
		v = vm.chunk.zeroValue(inst.Operand)
	}
	vm.push(v)
	return nil
}

func (vm *VM) execStore(inst Instruction) {
	name := vm.chunk.Constants[inst.Operand].Str
	vm.globals[name] = vm.pop()
}

func (vm *VM) execLoadArray(arrays map[string]*arrayValue, inst Instruction) error {
	name := vm.chunk.Constants[inst.Operand].Str
	arr := arrays[name]
	if arr == nil {
		arr = vm.implicitArray(arrays, inst.Operand)
	}
	if arr == nil || arr.dims == nil {
		return vm.basicError(errSubscript)
	}
	idx, err := vm.computeArrayIndex(arr)
	if err != nil {
		return err
	}
	vm.push(arr.data[idx])
	return nil
}

func (vm *VM) execStoreArray(arrays map[string]*arrayValue, inst Instruction) error {
	name := vm.chunk.Constants[inst.Operand].Str
	arr := arrays[name]
	if arr == nil {
		arr = vm.implicitArray(arrays, inst.Operand)
	}
	if arr == nil || arr.dims == nil {
		return vm.basicError(errSubscript)
	}
	val := vm.pop()
	idx, err := vm.computeArrayIndex(arr)
	if err != nil {
		return err
	}
	arr.data[idx] = val
	return nil
}

// implicitArray creates an array that is used without DIM, with the bound 10 for
// each index.  It returns nil when the number of indexes is not known.
func (vm *VM) implicitArray(arrays map[string]*arrayValue, nameIdx int32) *arrayValue {
	n := vm.chunk.ArrayDims[nameIdx]
	if n == 0 {
		return nil
	}
	arr := &arrayValue{lower: make([]int, n)}
	size := 1
	for i := 0; i < n; i++ {
		arr.lower[i] = vm.chunk.OptionBase
		arr.dims = append(arr.dims, 11-arr.lower[i])
		size *= arr.dims[i]
	}
	arr.data = make([]Value, size)
	for i := range arr.data {
		arr.data[i] = vm.chunk.zeroValue(nameIdx)
	}
	arrays[vm.chunk.Constants[nameIdx].Str] = arr
	return arr
}

// ---------------------------------------------------------------------------
// Control flow opcode handlers
// ---------------------------------------------------------------------------

func (vm *VM) execCall(inst Instruction) error {
	if len(vm.callStack) >= maxCallDepth {
		return vm.runtimeError("out of stack space")
	}
	vm.callStack = append(vm.callStack, CallFrame{
		ReturnAddr: vm.ip,
		LocalBase:  vm.sp,
		locals:     make(map[string]Value),
		arrays:     make(map[string]*arrayValue),
		refs:       vm.refArgs,
	})
	vm.refArgs = nil
	vm.ip = int(inst.Operand)
	return nil
}

func (vm *VM) execRet() error {
	if len(vm.callStack) == 0 {
		return vm.runtimeError("RETURN without CALL")
	}
	// EXIT SUB may be used inside a GOSUB of the SUB: drop those frames too.
	top := len(vm.callStack) - 1
	for top > 0 && vm.callStack[top].isGosub {
		top--
	}
	if vm.callStack[top].isGosub {
		// No procedure is running: EXIT SUB in a module-level GOSUB acts as RETURN.
		return vm.execReturn()
	}
	frame := vm.callStack[top]
	vm.callStack = vm.callStack[:top]
	vm.lastFrame = frame
	vm.ip = frame.ReturnAddr

	// Leave only the result, also if the body left values behind.
	if vm.sp > frame.LocalBase {
		result := vm.pop()
		vm.sp = frame.LocalBase
		vm.push(result)
	}
	return nil
}

func (vm *VM) execGosub(inst Instruction) error {
	if len(vm.callStack) >= maxCallDepth {
		return vm.runtimeError("out of stack space")
	}
	frame := CallFrame{ReturnAddr: vm.ip, isGosub: true}
	if n := len(vm.callStack); n > 0 {
		frame.locals = vm.callStack[n-1].locals
		frame.arrays = vm.callStack[n-1].arrays
		frame.refs = vm.callStack[n-1].refs
	}
	vm.callStack = append(vm.callStack, frame)
	vm.ip = int(inst.Operand)
	return nil
}

func (vm *VM) execReturn() error {
	if len(vm.callStack) == 0 || !vm.callStack[len(vm.callStack)-1].isGosub {
		return vm.basicError(errReturnWithoutGosub)
	}
	frame := vm.callStack[len(vm.callStack)-1]
	vm.callStack = vm.callStack[:len(vm.callStack)-1]
	vm.ip = frame.ReturnAddr
	return nil
}

// ---------------------------------------------------------------------------
// Type conversion opcode handlers
// ---------------------------------------------------------------------------

func (vm *VM) execToInt() {
	v := vm.pop()
	vm.push(IntVal(int64(runtime.ToInt16(v.asFloat()))))
}

func (vm *VM) execToLong() {
	v := vm.pop()
	vm.push(IntVal(int64(runtime.ToInt32(v.asFloat()))))
}

func (vm *VM) execToSingle() {
	v := vm.pop()
	vm.push(FloatVal(float64(float32(v.asFloat()))))
}

func (vm *VM) execToDouble() {
	v := vm.pop()
	vm.push(FloatVal(v.asFloat()))
}

func (vm *VM) execToString() {
	v := vm.pop()
	vm.push(StringVal(v.asString()))
}

// ---------------------------------------------------------------------------
// Array opcode handlers
// ---------------------------------------------------------------------------

// dimStringArray is set in the operand of OpDimArray for an array of strings.
const dimStringArray = 1 << 8

// dimKeepArray is set for a DIM that does not change an existing array.
const dimKeepArray = 1 << 9

// dimLower is set in the operand of OpDimArray when each upper bound on the stack
// has its lower bound below it.
const dimLower = 1 << 10

// dimDynamic is set in the operand of OpDimArray for an array that ERASE frees.
const dimDynamic = 1 << 11

// maxArraySize limits the number of elements, so that a wrong size is an error and
// does not use up the memory of the computer.
const maxArraySize = 1 << 26

func (vm *VM) execDimArray(arrays map[string]*arrayValue, inst Instruction) error {
	numDims := int(inst.Operand &^ (dimStringArray | dimKeepArray | dimLower | dimDynamic))
	nameVal := vm.pop()
	name := nameVal.Str

	dims, lower := make([]int, numDims), make([]int, numDims)
	totalSize := 1
	for i := numDims - 1; i >= 0; i-- {
		size := int(vm.pop().toLong()) + 1 // BASIC arrays are 0..N, so N+1 elements
		if inst.Operand&dimLower != 0 {
			lower[i] = int(vm.pop().toLong())
			size -= lower[i]
		}
		if size < 1 {
			return vm.basicError(errSubscript)
		}
		if size > maxArraySize/totalSize {
			return vm.basicError(errOutOfMemory)
		}
		dims[i] = size
		totalSize *= size
	}

	// Change an existing array in place: it may be a parameter, and then the
	// caller must see the REDIM.
	arr := arrays[name]
	if arr == nil {
		arr = &arrayValue{}
		arrays[name] = arr
	}
	if arr.dims != nil && inst.Operand&dimKeepArray != 0 {
		return nil
	}
	arr.dims, arr.lower = dims, lower
	arr.dynamic = inst.Operand&dimDynamic != 0
	arr.data = make([]Value, totalSize)
	if inst.Operand&dimStringArray != 0 {
		for i := range arr.data {
			arr.data[i] = StringVal("")
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Data opcode handlers
// ---------------------------------------------------------------------------

// execRead takes the next DATA item.  It pushes the item when the operand is -1,
// else it stores it in the global variable with that name.
func (vm *VM) execRead(inst Instruction) error {
	if vm.dataPtr >= len(vm.dataPool) {
		return vm.basicError(errOutOfData)
	}
	val := vm.dataPool[vm.dataPtr]
	vm.dataPtr++
	if inst.Operand < 0 {
		vm.push(val)
		return nil
	}
	vm.globals[vm.chunk.Constants[inst.Operand].Str] = val
	return nil
}

func (vm *VM) execRestore(inst Instruction) {
	target := int(inst.Operand)
	if target < 0 {
		vm.dataPtr = 0
	} else {
		vm.dataPtr = target
	}
}

// ---------------------------------------------------------------------------
// Array index computation
// ---------------------------------------------------------------------------

func (vm *VM) computeArrayIndex(arr *arrayValue) (int, error) {
	numDims := len(arr.dims)
	indices := make([]int, numDims)
	for i := numDims - 1; i >= 0; i-- {
		indices[i] = int(vm.pop().toLong())
	}

	// Compute flat index (row-major order).
	flat := 0
	multiplier := 1
	for i := numDims - 1; i >= 0; i-- {
		idx := indices[i] - arr.lower[i]
		if idx < 0 || idx >= arr.dims[i] {
			return 0, vm.basicError(errSubscript)
		}
		flat += idx * multiplier
		multiplier *= arr.dims[i]
	}
	return flat, nil
}
