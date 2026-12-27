package semantic

import (
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// Number of subscripts
//
// The number comes from the DIM. An array without a DIM has it from its first
// use, and an array parameter from the first call. So the uses and the calls are
// recorded, and checkDims compares them when the whole program is known.
// ---------------------------------------------------------------------------

// arrayInfo is what the checker knows about one array.
type arrayInfo struct {
	name    string
	elem    valueType
	dims    int // number of subscripts, or 0 if not known yet
	isParam bool
	typed   bool // elem comes from a DIM
	uses    []arrayUse
}

type arrayUse struct {
	pos  ast.Position
	dims int
}

// passing is an array argument for an array parameter.
type passing struct {
	from, to *arrayInfo
	pos      ast.Position

	// The argument is a name without parentheses: from is looked up at the end.
	scope *checkScope
	name  string
}

func (c *checker) declareArray(s *checkScope, d ast.DimDecl, redim bool) {
	name := strings.ToUpper(d.Name + d.TypeSuffix)
	a := s.arrays[name]
	if a == nil && redim { // the array can be one of the main program
		a = c.array(s, name, false)
	}
	if a == nil {
		a = &arrayInfo{name: d.Name + d.TypeSuffix}
		s.arrays[name] = a
	}
	switch t := c.typeNamed(d.ElementType, name); {
	case a.isParam:
	case !a.typed:
		a.elem, a.typed = t, true
	case d.ElementType != "" && a.elem != t:
		a.elem = valueType{}
	}
	switch n := len(d.Dimensions); {
	case a.isParam:
		a.uses = append(a.uses, arrayUse{d.BasePos, n})
	case a.dims == 0:
		a.dims = n
	case a.dims != n:
		c.wrongDims(d.BasePos, a, n)
	}
}

func (c *checker) wrongDims(pos ast.Position, a *arrayInfo, dims int) {
	c.errorf(pos, "wrong number of subscripts: the array %s has %d, not %d", a.name, a.dims, dims)
}

// array returns the array with this name in s. If there is none, it returns nil,
// or adds an array without DIM when create is true.
func (c *checker) array(s *checkScope, name string, create bool) *arrayInfo {
	if a := s.arrays[name]; a != nil {
		return a
	}
	if s.main != nil {
		if a := s.main.arrays[name]; a != nil {
			if s.isDefFn || s.main.sharedArrays[name] {
				return a
			}
			if s.bareShared[name] { // this array, or another one: see bareShared
				return &arrayInfo{name: name}
			}
		}
		if s.isDefFn {
			s = s.main
		}
	}
	if !create {
		return nil
	}
	a := &arrayInfo{name: name, elem: c.typeNamed("", name)}
	s.arrays[name] = a
	return a
}

// wholeArrayName returns the upper-cased name in A or A(), or "".
func wholeArrayName(e ast.Expression) string {
	switch e := e.(type) {
	case *ast.Identifier:
		return strings.ToUpper(e.Name + e.TypeSuffix)
	case *ast.ArrayAccess:
		if len(e.Indices) == 0 {
			return strings.ToUpper(e.Name + e.TypeSuffix)
		}
	}
	return ""
}

// arrayArgument checks the argument arg for the array parameter to.
func (c *checker) arrayArgument(s *checkScope, arg ast.Expression, to *arrayInfo) {
	if arg == nil {
		return
	}
	name := wholeArrayName(arg)
	if name == "" {
		c.expression(s, arg)
		c.mismatch(arg.Pos(), "the parameter %s is an array", to.name)
		return
	}
	p := passing{to: to, pos: arg.Pos(), scope: s, name: name}
	if _, ok := arg.(*ast.ArrayAccess); ok {
		p.from = c.array(s, name, true)
	}
	c.passings = append(c.passings, p)
}

// checkDims finds the number of subscripts of all arrays and reports the uses
// and arguments with another number.
func (c *checker) checkDims() {
	known := c.passings[:0]
	for _, p := range c.passings {
		if p.from == nil {
			p.from = c.array(p.scope, p.name, false)
		}
		switch {
		case p.from == nil:
			c.mismatch(p.pos, "%s is no array, but the parameter %s is one", p.name, p.to.name)
		case conflict(p.from.elem, p.to.elem):
			c.mismatch(p.pos, "the elements of %s are not of the type of the parameter %s", p.from.name, p.to.name)
		default:
			known = append(known, p)
		}
	}
	c.passings = known

	var scopes []*checkScope
	scopes = append(scopes, c.main)
	for _, p := range c.procs {
		scopes = append(scopes, p.scope)
	}
	fromUse := func(params bool) {
		for _, s := range scopes {
			for _, a := range s.arrays {
				if a.dims == 0 && a.isParam == params && len(a.uses) > 0 {
					a.dims = a.uses[0].dims
				}
			}
		}
	}
	c.passDims(false)
	fromUse(false)
	c.passDims(false)
	fromUse(true)
	c.passDims(true)

	checked := make(map[*arrayInfo]bool) // a shared array is in several scopes
	for _, s := range scopes {
		for _, a := range s.arrays {
			for _, use := range a.uses {
				if !checked[a] && use.dims != a.dims {
					c.wrongDims(use.pos, a, use.dims)
				}
			}
			checked[a] = true
		}
	}
	for _, p := range c.passings {
		if p.from.dims != 0 && p.to.dims != 0 && p.from.dims != p.to.dims {
			c.errorf(p.pos, "wrong number of subscripts: the array %s has %d, but the parameter %s has %d",
				p.from.name, p.from.dims, p.to.name, p.to.dims)
		}
	}
}

// passDims gives parameters the number of subscripts of their arguments, and
// with back also the arguments that of the parameters.
func (c *checker) passDims(back bool) {
	for changed := true; changed; {
		changed = false
		for _, p := range c.passings {
			switch {
			case p.to.dims == 0 && p.from.dims != 0:
				p.to.dims, changed = p.from.dims, true
			case back && p.from.dims == 0 && p.to.dims != 0:
				p.from.dims, changed = p.to.dims, true
			}
		}
	}
}
