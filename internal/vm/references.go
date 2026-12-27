package vm

import (
	"strings"

	"github.com/loabletech/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// References
//
// A by-reference parameter with the type of its argument is another name of the
// caller's variable: a change is seen at once through SHARED, and through a
// second parameter for the same variable. An argument of another type is copied,
// and written back after the call if the parameter has changed. If such a variable
// is passed twice, the second parameter is another name of the first one.
// ---------------------------------------------------------------------------

// varRef is a variable in vars, or an array element.
type varRef struct {
	vars map[string]Value // nil for a parameter of the same call, and for elem
	name string
	elem *Value
}

// Kinds of the target of OpRefArg. refElement is added for an array element.
const (
	refGlobal  = iota
	refLocal   // of the caller
	refParam   // of the same call
	refElement = 4
)

func (f *CallFrame) load(name string) (Value, bool) {
	if ref, ok := f.refs[name]; ok {
		switch {
		case ref.elem != nil:
			return *ref.elem, true
		case ref.vars != nil:
			v, ok := ref.vars[ref.name]
			return v, ok
		}
		name = ref.name
	}
	v, ok := f.locals[name]
	return v, ok
}

func (f *CallFrame) store(name string, v Value) {
	if ref, ok := f.refs[name]; ok {
		switch {
		case ref.elem != nil:
			*ref.elem = v
			return
		case ref.vars != nil:
			ref.vars[ref.name] = v
			return
		}
		name = ref.name
	}
	f.locals[name] = v
}

// emitRefArgs emits OpRefArg for the arguments that need no copy, and returns the
// others.
func (c *Compiler) emitRefArgs(backs []copyBack, line int) []copyBack {
	var copies []copyBack
	for _, b := range backs {
		length, fixed := c.fixedLength(b.target, line)
		paramLength, paramFixed := c.fixedLength(b.param, line)
		if c.valueType(b.param) == c.valueType(b.target) && fixed == paramFixed && length == paramLength {
			kind := int64(refGlobal)
			if c.isLocal[b.target] {
				kind = refLocal
			}
			c.emitRefArg(b, b.target, kind, line)
			continue
		}
		shared := false
		for _, first := range copies {
			if len(b.indices) == 0 && first.target == b.target && c.valueType(first.param) == c.valueType(b.param) {
				c.emitRefArg(b, first.param, refParam, line)
				shared = true
				break
			}
		}
		if !shared {
			copies = append(copies, b)
		}
	}
	return copies
}

func (c *Compiler) emitRefArg(b copyBack, target int32, kind int64, line int) {
	for _, idx := range b.indices {
		c.emit(OpLoad, idx, line)
	}
	if len(b.indices) > 0 {
		kind |= refElement
	}
	c.emit(OpPush, b.param, line)
	c.emit(OpPush, c.addConstant(IntVal(kind)), line)
	c.emit(OpRefArg, target, line)
}

// checkArrayArg reports an array argument whose elements have another type than
// those of the parameter. compileArrayArg reports a wrong TYPE.
func (c *Compiler) checkArrayArg(arg ast.Expression, p *procInfo, param ast.Parameter, isRecord bool, line int) {
	idx := c.boundsArray(arg)
	if idx < 0 || isRecord || c.recVars[idx] != "" {
		return
	}
	own := c.localIndexIn(p, strings.ToUpper(param.Name))
	c.declareType(own, param.Type)
	if c.valueType(idx) != c.valueType(own) {
		c.addError("type mismatch: an array argument of %s has another type than the parameter %s at line %d", p.name, param.Name, line)
	}
}

func (vm *VM) execRefArg(inst Instruction) error {
	kind, param := vm.pop().asInt(), vm.pop().Str
	name := vm.chunk.Constants[inst.Operand].Str
	vars, arrays := vm.globals, vm.arrays
	var refs map[string]varRef
	if kind&refLocal != 0 {
		frame := &vm.callStack[len(vm.callStack)-1]
		vars, arrays, refs = frame.locals, frame.arrays, frame.refs
	}
	ref := varRef{vars: vars, name: name}
	switch {
	case kind&refElement != 0:
		idx, err := vm.computeArrayIndex(arrays[name])
		if err != nil {
			return err
		}
		ref = varRef{elem: &arrays[name].data[idx]}
	case kind == refParam:
		ref.vars = nil
	default:
		if own, ok := refs[name]; ok { // the caller's variable is a reference too
			ref = own
			if ref.vars == nil && ref.elem == nil {
				ref.vars = vars
			}
		}
	}
	if vm.refArgs == nil {
		vm.refArgs = make(map[string]varRef)
	}
	vm.refArgs[param] = ref
	return nil
}
