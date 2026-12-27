package vm

import (
	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// References
//
// A by-reference parameter with the type of its argument is another name of the
// caller's variable: a change is seen at once through SHARED, and through a
// second parameter for the same variable. If a numeric argument has another type,
// each access converts the value. A STRING * n variable is copied, and written back
// after the call if the parameter has changed. If such a variable is passed twice,
// the second parameter is another name of the first one.
// ---------------------------------------------------------------------------

// varRef is a variable in vars, or an array element.
type varRef struct {
	vars map[string]Value // nil for a parameter of the same call, and for elem
	name string
	elem *Value
	conv *refConv // set if the types differ; the other fields are not used
}

// refConv is a reference whose variable has another numeric type than the parameter.
// The parameter keeps the digits that the variable cannot hold.
type refConv struct {
	target        varRef
	param, stored byte  // types of the parameter and of the variable
	value         Value // last value of the parameter
	written       Value // what it became in the variable
}

func (r varRef) load() (Value, bool) {
	switch {
	case r.conv != nil:
		v, ok := r.conv.target.load()
		if !ok {
			return v, false
		}
		if v != r.conv.written { // changed under another name
			r.conv.value, r.conv.written = convertNumber(v, r.conv.param), v
		}
		return r.conv.value, true
	case r.elem != nil:
		return *r.elem, true
	}
	v, ok := r.vars[r.name]
	return v, ok
}

func (r varRef) store(v Value) {
	switch {
	case r.conv != nil:
		r.conv.value, r.conv.written = v, convertNumber(v, r.conv.stored)
		r.conv.target.store(r.conv.written)
	case r.elem != nil:
		*r.elem = v
	default:
		r.vars[r.name] = v
	}
}

// Kinds of the target of OpRefArg. refElement is added for an array element. The
// types of the parameter and the variable are in bits 8 to 23 if they differ.
const (
	refGlobal  = iota
	refLocal   // of the caller
	refParam   // of the same call
	refElement = 4
)

// isVariable reports whether r is not a parameter of the same call.
func (r varRef) isVariable() bool { return r.vars != nil || r.elem != nil || r.conv != nil }

func (f *CallFrame) load(name string) (Value, bool) {
	if ref, ok := f.refs[name]; ok {
		if ref.isVariable() {
			return ref.load()
		}
		name = ref.name
	}
	v, ok := f.locals[name]
	return v, ok
}

func (f *CallFrame) store(name string, v Value) {
	if ref, ok := f.refs[name]; ok {
		if ref.isVariable() {
			ref.store(v)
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
		paramType, targetType := c.valueType(b.param), c.valueType(b.target)
		_, fixed := c.chunk.FixedLens[b.target] // a parameter has no fixed length
		if paramType == targetType && !fixed || paramType != '$' && targetType != '$' {
			kind := int64(refGlobal)
			if c.isLocal[b.target] {
				kind = refLocal
			}
			if paramType != targetType {
				kind |= int64(paramType)<<8 | int64(targetType)<<16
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
	own := c.localIndexIn(p, paramKey(param))
	c.declareType(own, param.Type)
	if c.valueType(idx) != c.valueType(own) {
		c.addError("type mismatch: an array argument of %s has another type than the parameter %s at line %d", p.name, param.Name, line)
	}
}

func (vm *VM) execRefArg(inst Instruction) error {
	kind, param := vm.pop().asInt(), vm.pop().Str
	paramType, targetType := byte(kind>>8), byte(kind>>16)
	kind &= 0xFF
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
			if !ref.isVariable() {
				ref.vars = vars
			}
		}
	}
	if paramType != 0 {
		ref = varRef{conv: &refConv{target: ref, param: paramType, stored: targetType, written: StringVal("")}}
	}
	if vm.refArgs == nil {
		vm.refArgs = make(map[string]varRef)
	}
	vm.refArgs[param] = ref
	return nil
}
