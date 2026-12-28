package semantic

import (
	"maps"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// dimKey names one variable for the duplicate DIM check. The scalar A and the
// array A() are different variables in BASIC, but the symbol table has only one
// entry per name, so the check keeps its own state in Resolver.dims:
//
//   - true: a DIM is in effect at this point of the program
//   - false: there was a DIM, but only in a sibling branch, or an ERASE ended it
//   - no entry: no DIM so far
type dimKey struct {
	scope *Scope
	name  string // upper-cased, with type suffix
	array bool
}

// dimKeyFor returns the key for name in the current scope, or in the global
// scope when sym (the symbol that name refers to, may be nil) lives there.
func (r *Resolver) dimKeyFor(name string, array bool, sym *Symbol) dimKey {
	scope := r.Table.CurrentScope
	if sym != nil && sym.Scope == r.Table.GlobalScope.Name {
		scope = r.Table.GlobalScope
	}
	return dimKey{scope, strings.ToUpper(name), array}
}

// markDim records a DIM of name. It returns false if the DIM is a duplicate.
// existing is the symbol of that name in the current scope, or nil.
func (r *Resolver) markDim(name string, array bool, existing *Symbol) bool {
	if !array && existing != nil && existing.IsArrayParam {
		existing = nil // the scalar is another variable
	}
	if array && existing != nil && existing.Type == SymVariable && r.sharedScalars[r.dimKeyFor(name, false, nil)] {
		existing = nil // only the scalar is shared: the array belongs to the procedure
	}
	key := r.dimKeyFor(name, array, existing)
	active, seen := r.dims[key]
	if active {
		return false
	}
	if existing != nil {
		switch existing.Type {
		case SymSub, SymFunction, SymDefFn:
			return false
		case SymVariable:
			// A scalar that was used before its DIM is a duplicate too, unless
			// it comes from a DIM in a sibling branch.
			if !array && !seen {
				return false
			}
			// In a procedure, SHARED has already declared the scalar.
			if !array && r.Table.CurrentScope != r.Table.GlobalScope && existing.Scope == r.Table.GlobalScope.Name {
				return false
			}
		}
	}
	r.dims[key] = true
	return true
}

// markShared allows a DIM of the scalar name in the main program after a SHARED
// in a procedure that stands before it.
func (r *Resolver) markShared(name string) {
	r.dims[dimKey{r.Table.GlobalScope, strings.ToUpper(name), false}] = false
}

// markErased allows a new DIM of the array name.
func (r *Resolver) markErased(name string) {
	r.dims[r.dimKeyFor(name, true, nil)] = false
	r.dims[r.dimKeyFor(name, true, r.Table.Lookup(name))] = false
}

// markParam records that a parameter is already declared.
func (r *Resolver) markParam(p ast.Parameter) {
	if !p.IsArray {
		r.dims[r.dimKeyFor(p.Name, false, nil)] = true
	} else {
		r.dims[r.dimKeyFor(p.Name, true, nil)] = true
		r.Table.Lookup(p.Name).IsArrayParam = true
	}
}

// resolveBranch resolves one branch of an IF or SELECT CASE. The branch starts
// with the DIM state before the block, so that it does not see a DIM of a
// sibling branch. Its result is merged into after: a DIM in any branch counts
// after the block, and so does an ERASE in any branch.
func (r *Resolver) resolveBranch(body []ast.Statement, before, after map[dimKey]bool) {
	r.dims = maps.Clone(before)
	for key, active := range after {
		if _, ok := r.dims[key]; !ok && active {
			r.dims[key] = false // DIM in a sibling branch
		}
	}
	for _, stmt := range body {
		r.resolveStatement(stmt)
	}
	for key, active := range r.dims {
		if before[key] {
			after[key] = after[key] && active
		} else {
			after[key] = after[key] || active
		}
	}
}
