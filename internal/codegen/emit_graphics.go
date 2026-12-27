package codegen

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/loabletech/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// Graphics drawing commands: CIRCLE, LINE, PSET, PAINT, VIEW
// ---------------------------------------------------------------------------

// emitPoint returns the two coordinates of a point as float64 expressions.
// With STEP they are relative to the last point.
func (g *CodeGenerator) emitPoint(x, y ast.Expression, step bool) (string, string) {
	xs := "float64(" + g.emitExpr(x) + ")"
	ys := "float64(" + g.emitExpr(y) + ")"
	if step {
		return "rt.LastX()+" + xs, "rt.LastY()+" + ys
	}
	return xs, ys
}

func (g *CodeGenerator) emitCircle(s *ast.CircleStmt) {
	x, y := g.emitPoint(s.X, s.Y, s.IsStep)
	radius := g.emitExpr(s.Radius)
	color := "rt.GetForegroundColor()"
	if s.Color != nil {
		color = "float64(" + g.emitExpr(s.Color) + ")"
	}
	start := "0"
	if s.Start != nil {
		start = g.emitExpr(s.Start)
	}
	end := "0"
	if s.End != nil {
		end = g.emitExpr(s.End)
	}
	aspect := "1"
	if s.Aspect != nil {
		aspect = g.emitExpr(s.Aspect)
	}
	g.writeLinef("rt.Circle(%s, %s, float64(%s), %s, float64(%s), float64(%s), float64(%s))",
		x, y, radius, color, start, end, aspect)
}

func (g *CodeGenerator) emitLine(s *ast.LineStmt) {
	x1, y1 := "rt.LastX()", "rt.LastY()" // LINE -(x,y) starts at the last point
	if s.X1 != nil && s.Y1 != nil {
		x1, y1 = g.emitPoint(s.X1, s.Y1, s.IsStep)
	}
	x2, y2 := g.emitPoint(s.X2, s.Y2, false)
	color := "rt.GetForegroundColor()"
	if s.Color != nil {
		color = "float64(" + g.emitExpr(s.Color) + ")"
	}
	boxMode := strconv.Quote(s.BoxMode)
	if s.Style != nil {
		boxMode += ", " + g.bitOperand(s.Style, g.emitExpr(s.Style))
	}
	if s.IsStep2 {
		// The second point is relative to the first one, which must be
		// evaluated only once.
		g.writeLinef("{ lineX_, lineY_ := %s, %s; rt.DrawLine(lineX_, lineY_, lineX_+%s, lineY_+%s, %s, %s) }",
			x1, y1, x2, y2, color, boxMode)
		return
	}
	g.writeLinef("rt.DrawLine(%s, %s, %s, %s, %s, %s)",
		x1, y1, x2, y2, color, boxMode)
}

func (g *CodeGenerator) emitPset(s *ast.PsetStatement) {
	x, y := g.emitPoint(s.X, s.Y, s.IsStep)
	color := "rt.GetForegroundColor()"
	if s.IsPreset && s.Color == nil {
		// PRESET with no color uses the background color.
		color = "rt.GetBackgroundColor()"
	} else if s.Color != nil {
		color = "float64(" + g.emitExpr(s.Color) + ")"
	}
	g.writeLinef("rt.Pset(%s, %s, %s)", x, y, color)
}

func (g *CodeGenerator) emitPaint(s *ast.PaintStmt) {
	x, y := g.emitPoint(s.X, s.Y, s.IsStep)
	fillColor := "rt.GetForegroundColor()"
	if s.FillColor != nil {
		fillColor = "float64(" + g.emitExpr(s.FillColor) + ")"
	}
	borderColor := fillColor
	if s.BorderColor != nil {
		borderColor = "float64(" + g.emitExpr(s.BorderColor) + ")"
	}
	g.writeLinef("rt.Paint(%s, %s, %s, %s)", x, y, fillColor, borderColor)
}

func (g *CodeGenerator) emitView(s *ast.ViewStatement) {
	if s.IsPrint {
		top := "1"
		bottom := "25"
		if s.Top != nil {
			top = g.intExpr(s.Top)
		}
		if s.Bottom != nil {
			bottom = g.intExpr(s.Bottom)
		}
		g.writeLinef("rt.ViewPrint(float64(%s), float64(%s))", top, bottom)
		return
	}
	if s.X1 == nil {
		g.writeLine("rt.ViewReset()")
		return
	}
	x1, y1 := g.emitPoint(s.X1, s.Y1, false)
	x2, y2 := g.emitPoint(s.X2, s.Y2, false)
	fn := "ViewPort"
	if s.IsScreen {
		fn = "ViewPortScreen"
	}
	// -1 means no fill and no border.
	fillColor := "-1"
	if s.FillColor != nil {
		fillColor = g.emitExpr(s.FillColor)
	}
	borderColor := "-1"
	if s.BorderColor != nil {
		borderColor = g.emitExpr(s.BorderColor)
	}
	g.writeLinef("rt.%s(%s, %s, %s, %s, float64(%s), float64(%s))",
		fn, x1, y1, x2, y2, fillColor, borderColor)
}

func (g *CodeGenerator) emitWindow(s *ast.WindowStatement) {
	if s.X1 == nil {
		g.writeLine("rt.WindowReset()")
		return
	}
	x1, y1 := g.emitPoint(s.X1, s.Y1, false)
	x2, y2 := g.emitPoint(s.X2, s.Y2, false)
	g.writeLinef("rt.SetWindow(%s, %s, %s, %s, %t)", x1, y1, x2, y2, s.IsScreen)
}

// ---------------------------------------------------------------------------
// LOCATE / COLOR
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitLocate(s *ast.LocateStatement) {
	g.writeLinef("rt.Locate(%s, %s)", g.optionalInt(s.Row), g.optionalInt(s.Col))
}

// optionalInt emits expr as an int, or -1 if the argument was left out.
func (g *CodeGenerator) optionalInt(expr ast.Expression) string {
	if expr == nil {
		return "-1"
	}
	return g.notNegative(expr)
}

func (g *CodeGenerator) emitColor(s *ast.ColorStatement) {
	g.writeLinef("rt.SetColor(%s, %s)", g.optionalInt(s.Foreground), g.optionalInt(s.Background))
}

// ---------------------------------------------------------------------------
// Graphics GET / PUT (sprite capture and blit)
// ---------------------------------------------------------------------------

// unusedZero reports whether the elements of the array with the Go name that
// have a subscript 0 do not exist in BASIC: OPTION BASE 1 without a lower bound.
func (g *CodeGenerator) unusedZero(name string) bool {
	b := g.boundsOf(name)
	return g.optionBase() == 1 && !b.hasLower() && !slices.Contains(b.explicit, true)
}

// spriteWhole emits a whole array with one dimension for spriteArray.
func (g *CodeGenerator) spriteWhole(name, elem string, pointer bool) string {
	switch {
	case g.unusedZero(name) && pointer:
		return fmt.Sprintf("func() *[]%s { a_ := %s[1:]; return &a_ }()", elem, name)
	case g.unusedZero(name):
		return name + "[1:]"
	case pointer:
		return "&" + name
	}
	return name + "[:]"
}

// spriteArray emits the array operand of GET (a pointer to a slice) or PUT (a
// slice). A(n) is the part of the array that starts at element n. For an array
// with two or more dimensions see spriteMulti.
func (g *CodeGenerator) spriteArray(e ast.Expression, pointer bool) string {
	switch e := e.(type) {
	case *ast.Identifier:
		name := g.useArray(e.Name+e.TypeSuffix, 1)
		return g.spriteWhole(name, g.arrayElemType(e.Name+e.TypeSuffix), pointer)
	case *ast.ArrayAccess:
		name := g.useArray(e.Name+e.TypeSuffix, len(e.Indices))
		if len(e.Indices) == 1 {
			part := fmt.Sprintf("%s[int(%s)%s:]", name, g.wholeNumber(e.Indices[0], g.emitExpr(e.Indices[0])), g.boundsOf(name).offset(0, "-"))
			if pointer {
				return fmt.Sprintf("func() *[]%s { a_ := %s; return &a_ }()", g.arrayElemType(e.Name+e.TypeSuffix), part)
			}
			return part
		}
		return g.spriteWhole(name, g.arrayElemType(e.Name+e.TypeSuffix), pointer)
	}
	return g.emitExpr(e)
}

// spriteMulti returns what GET and PUT need for an array with two or more
// dimensions: the element type, the array, and the index of the first element
// as further arguments. ok is false for another operand.
func (g *CodeGenerator) spriteMulti(e ast.Expression) (elem, array, index string, ok bool) {
	var name string
	var indices []ast.Expression
	switch e := e.(type) {
	case *ast.Identifier:
		name = e.Name + e.TypeSuffix
	case *ast.ArrayAccess:
		name, indices = e.Name+e.TypeSuffix, e.Indices
	default:
		return "", "", "", false
	}
	array = g.useArray(name, len(indices))
	if g.arrayDimsOf(array) < 2 {
		return "", "", "", false
	}
	first := ""
	if g.unusedZero(array) {
		first = "-1"
	}
	for d, idx := range indices {
		index += ", " + g.bitOperand(idx, g.emitExpr(idx)) + g.boundsOf(array).offset(d, "-") + first
	}
	if first != "" {
		return g.arrayElemType(name), "rt.SpriteFromOne(" + array + ")", index, true
	}
	return g.arrayElemType(name), array, index, true
}

// emitPalette emits PALETTE and PALETTE USING.
func (g *CodeGenerator) emitPalette(s *ast.PaletteStatement) {
	switch {
	case s.Array != nil:
		name := ""
		switch e := s.Array.(type) {
		case *ast.Identifier:
			name = e.Name + e.TypeSuffix
		case *ast.ArrayAccess:
			name = e.Name + e.TypeSuffix
		}
		if elem := g.arrayElemType(name); name == "" || g.isFuncName(name) || numericWidth(elem) < 0 {
			g.fail(s.Pos().Line, "PALETTE USING requires a numeric array")
			return
		}
		if elem, array, index, ok := g.spriteMulti(s.Array); ok {
			g.writeLinef("rt.PaletteUsing(rt.SpriteValues[%s](%s%s))", elem, array, index)
			return
		}
		g.writeLinef("rt.PaletteUsing(%s)", g.spriteArray(s.Array, false))
	case s.Index == nil:
		g.writeLine("rt.PaletteReset()")
	default:
		g.writeLinef("rt.PaletteRemap(%s, %s)", g.intExpr(s.Index), g.intExpr(s.Color))
	}
}

func (g *CodeGenerator) emitGraphicsGet(s *ast.GraphicsGetStatement) {
	x1, y1 := g.emitPoint(s.X1, s.Y1, s.IsStep)
	x2 := "0"
	y2 := "0"
	if s.X2 != nil && s.Y2 != nil {
		x2, y2 = g.emitPoint(s.X2, s.Y2, false)
	}
	fn := "GraphicsGet"
	elem, array, index, ok := g.spriteMulti(s.ArrayVar)
	if ok {
		fn, array = "GraphicsGetMulti["+elem+"]", array+index
	} else {
		array = g.spriteArray(s.ArrayVar, true)
	}
	if s.IsStep2 {
		// As in emitLine: relative to the first point, evaluated only once.
		g.writeLinef("{ getX_, getY_ := %s, %s; rt.%s(getX_, getY_, getX_+%s, getY_+%s, %s) }",
			x1, y1, fn, x2, y2, array)
		return
	}
	g.writeLinef("rt.%s(%s, %s, %s, %s, %s)", fn, x1, y1, x2, y2, array)
}

func (g *CodeGenerator) emitGraphicsPut(s *ast.GraphicsPutStatement) {
	x, y := g.emitPoint(s.X, s.Y, s.IsStep)
	action := strconv.Quote(s.Action)
	if elem, array, index, ok := g.spriteMulti(s.ArrayVar); ok {
		g.writeLinef("rt.GraphicsPutMulti[%s](%s, %s, %s, %s%s)", elem, x, y, array, action, index)
		return
	}
	array := g.spriteArray(s.ArrayVar, false)
	g.writeLinef("rt.GraphicsPut(%s, %s, %s, %s)", x, y, array, action)
}
