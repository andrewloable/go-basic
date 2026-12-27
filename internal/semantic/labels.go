package semantic

import (
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// defineLabel records a label of the procedure proc and reports a duplicate.
func (r *Resolver) defineLabel(proc ast.Statement, name string, pos ast.Position) {
	key := labelKey{proc, strings.ToUpper(name)}
	if first, ok := r.labels[key]; ok {
		r.addError(pos.Line, pos.Column, "duplicate label %q (previously at %d:%d)", name, first.Line, first.Column)
		return
	}
	r.labels[key] = pos
}

// labelDefined reports whether the target of a jump or RESTORE exists.
func (r *Resolver) labelDefined(ref labelRef) bool {
	name := strings.ToUpper(ref.name)
	if !ref.any {
		_, ok := r.labels[labelKey{ref.proc, name}]
		return ok
	}
	for key := range r.labels {
		if key.name == name {
			return true
		}
	}
	return false
}

// addLabelRefs records jump targets in the current procedure, which Resolve
// checks after the full walk.
func (r *Resolver) addLabelRefs(pos ast.Position, targets ...string) {
	for _, target := range targets {
		r.labelRefs = append(r.labelRefs, labelRef{proc: r.labelScope, name: target, line: pos.Line, column: pos.Column})
	}
}

// addMainLabelRef records the target of ON ERROR GOTO or ON event GOSUB. The
// handler is always in the main program, also when the statement is in a SUB.
func (r *Resolver) addMainLabelRef(pos ast.Position, target string) {
	r.labelRefs = append(r.labelRefs, labelRef{name: target, line: pos.Line, column: pos.Column})
}

// addAnyLabelRef records the target of RESTORE. DATA is global, so the label
// can be in any procedure.
func (r *Resolver) addAnyLabelRef(pos ast.Position, target string) {
	r.labelRefs = append(r.labelRefs, labelRef{any: true, name: target, line: pos.Line, column: pos.Column})
}
