package semantic

import (
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// procedure checks the body of a SUB, FUNCTION or DEF FN.
func (c *checker) procedure(stmt ast.Statement, p *procedure) {
	for _, param := range p.params {
		c.variableName(p.scope, param.BasePos, param.Name, param.IsArray)
		if !param.IsArray && !p.isSub && c.procedureNamed(strings.ToUpper(param.Name)) == p {
			c.duplicateProc(param.BasePos, param.Name, p)
		}
		c.asType(param.BasePos, param.Type)
	}
	if fn, ok := stmt.(*ast.FunctionDeclaration); ok {
		c.asType(fn.BasePos, fn.ReturnType)
	}
	if fn, ok := stmt.(*ast.DefFnDeclaration); ok && fn.SingleLineExpr != nil {
		p.scope.resultName = "" // the name in the expression is a call
		c.assign(p.scope, fn.SingleLineExpr.Pos(), p.result, fn.SingleLineExpr)
	}
	c.statements(p.scope, p.body)
	c.duplicateConsts(p.body)
}

func (c *checker) statements(s *checkScope, stmts []ast.Statement) {
	for _, stmt := range stmts {
		c.statement(s, stmt)
	}
}

// statement checks one statement and the blocks in it.
func (c *checker) statement(s *checkScope, stmt ast.Statement) {
	switch st := stmt.(type) {
	case *ast.LetStatement:
		c.let(s, st)
	case *ast.ArrayAssignment:
		c.assign(s, st.BasePos, c.target(s, st.Array), st.Value)
	case *ast.FieldAssignStatement:
		c.assign(s, st.BasePos, c.field(s, st.BasePos, st.Object, st.Field), st.Value)
	case *ast.FnAssignStatement:
		t := valueType{}
		if baseName(s.resultName) == "FN"+strings.ToUpper(st.Name) {
			t = s.resultType
		} else {
			c.errorf(st.BasePos, "FN %s gets a value outside of its DEF FN", st.Name)
		}
		c.assign(s, st.BasePos, t, st.Value)
	case *ast.MidAssignStatement:
		c.textTarget(s, st.Target)
		c.number(s, st.Start, st.Length)
		c.text(s, st.Value)

	case *ast.ConstStatement:
		c.constStatement(s, st)
	case *ast.DimStatement:
		for _, d := range st.Declarations {
			c.declaration(s, d, len(d.Dimensions) > 0)
		}
	case *ast.RedimStatement:
		for _, d := range st.Declarations {
			if len(d.Dimensions) == 0 {
				c.errorf(d.BasePos, "REDIM needs the bounds of the array %s", d.Name)
			}
			c.declaration(s, d, len(d.Dimensions) > 0)
		}
	case *ast.ScopeStatement:
		c.scopeStatement(s, st)
	case *ast.TypeBlockStatement:
		c.typeBlock(s, st)
	case *ast.DefFnDeclaration: // those of the main program are in c.procs
		if s != c.main {
			c.errorf(st.BasePos, "DEF FN must be in the main program, not in a SUB or FUNCTION")
		} else {
			c.errorf(st.BasePos, "DEF FN inside of a block is not supported")
		}

	case *ast.IfStatement:
		c.number(s, st.Condition)
		c.statements(s, st.ThenBlock)
		for _, clause := range st.ElseIfClauses {
			c.number(s, clause.Condition)
			c.statements(s, clause.Body)
		}
		c.statements(s, st.ElseBlock)
	case *ast.ForStatement:
		if st.Counter != nil {
			c.numberTarget(s, st.Counter)
		}
		c.number(s, st.Start, st.End, st.Step)
		c.statements(s, st.Body)
	case *ast.WhileStatement:
		c.number(s, st.Condition)
		c.statements(s, st.Body)
	case *ast.DoLoopStatement:
		c.number(s, st.Condition)
		c.statements(s, st.Body)
	case *ast.SelectCaseStatement:
		c.selectCase(s, st)
	case *ast.OnComputedGotoStatement:
		c.number(s, st.Expr)
	case *ast.OnComputedGosubStatement:
		c.number(s, st.Expr)
	case *ast.OnEventGosubStatement:
		c.number(s, st.EventParam)
	case *ast.ErrorStatement:
		c.number(s, st.Code)

	case *ast.SwapStatement:
		a, b := c.target(s, st.Var1), c.target(s, st.Var2)
		if conflict(a, b) {
			c.mismatch(st.BasePos, "SWAP of %s and %s", a, b)
		}
	case *ast.IncrStatement:
		c.increment(s, st.Variable, st.Amount)
	case *ast.DecrStatement:
		c.increment(s, st.Variable, st.Amount)

	case *ast.PrintStatement:
		c.text(s, st.Format)
		c.printItems(s, st.Expressions...)
	case *ast.ReadStatement:
		c.needVariable(st.BasePos, st.Variables)
		c.inputTargets(s, st.Variables, st.IsLineInput)
	case *ast.FileInputStatement:
		c.needVariable(st.BasePos, st.Variables)
		c.number(s, st.FileNum)
		if st.IsBinaryGet && len(st.Variables) == 1 {
			c.needVariable(st.BasePos, nil)
		} else if st.IsBinaryGet && len(st.Variables) > 1 { // GET$ file, count, variable
			c.number(s, st.Variables[0])
			c.inputTargets(s, st.Variables[1:], true)
		} else if !st.IsBinaryGet {
			c.inputTargets(s, st.Variables, false) // LINE INPUT # also reads a number
		}
	case *ast.FilePrintStatement:
		c.number(s, st.FileNum)
		c.text(s, st.Format)
		if st.IsBinaryPut {
			c.text(s, st.Expressions...)
		} else {
			c.printItems(s, st.Expressions...)
		}
	case *ast.FileWriteStatement:
		c.number(s, st.FileNum)
		c.printable(s, st.Expressions...)
	case *ast.OpenStatement:
		c.text(s, st.ModeExpr, st.Filename)
		c.number(s, st.FileNum, st.RecLen)
	case *ast.CloseStatement:
		c.number(s, st.FileNums...)
	case *ast.GetStatement:
		c.number(s, st.FileNum, st.RecordOrPos)
		c.target(s, st.Variable)
	case *ast.PutStatement:
		c.number(s, st.FileNum, st.RecordOrPos)
		c.expression(s, st.Variable)
	case *ast.SeekStatement:
		c.number(s, st.FileNum, st.Position)
	case *ast.FieldStatement:
		c.number(s, st.FileNum)
		for _, f := range st.Fields {
			c.number(s, f.Length)
			c.textTarget(s, f.Target)
		}
	case *ast.LsetStatement:
		c.lset(s, st.Target, st.Value, true)
	case *ast.RsetStatement:
		c.lset(s, st.Target, st.Value, false)
	case *ast.KillStatement:
		c.text(s, st.Filename)
	case *ast.NameStatement:
		c.text(s, st.OldName, st.NewName)
	case *ast.ChdirStatement:
		c.text(s, st.Path)
	case *ast.MkdirStatement:
		c.text(s, st.Path)
	case *ast.RmdirStatement:
		c.text(s, st.Path)
	case *ast.ShellStatement:
		c.text(s, st.Command)

	case *ast.DelayStatement:
		c.number(s, st.Seconds)
	case *ast.RandomizeStatement:
		c.number(s, st.Seed)
	case *ast.PokeStatement:
		c.number(s, st.Address, st.Value)
	case *ast.BeepStatement:
		c.number(s, st.Count)
	case *ast.SoundStatement:
		c.number(s, st.Frequency, st.Duration)
	case *ast.PlayStatement:
		c.text(s, st.CommandString)
	case *ast.DrawStmt:
		c.text(s, st.CommandString)
	case *ast.LocateStatement:
		c.number(s, st.Row, st.Col, st.Cursor)
	case *ast.ClsStatement:
		c.number(s, st.Mode)
	case *ast.ScreenStatement:
		c.number(s, st.Mode, st.ColorSwitch, st.ActivePage, st.VisualPage)
	case *ast.ColorStatement:
		c.number(s, st.Foreground, st.Background, st.Border)
	case *ast.PaletteStatement:
		c.number(s, st.Index, st.Color)
		c.arrayPart(s, st.Array)
	case *ast.PsetStatement:
		c.number(s, st.X, st.Y, st.Color)
	case *ast.LineStmt:
		c.number(s, st.X1, st.Y1, st.X2, st.Y2, st.Color, st.Style)
	case *ast.CircleStmt:
		c.number(s, st.X, st.Y, st.Radius, st.Color, st.Start, st.End, st.Aspect)
	case *ast.PaintStmt:
		c.number(s, st.X, st.Y, st.BorderColor)
		if c.expression(s, st.FillColor).kind == stringKind {
			c.errorf(st.FillColor.Pos(), "PAINT with a pattern is not supported")
		}
	case *ast.ViewStatement:
		c.number(s, st.X1, st.Y1, st.X2, st.Y2, st.FillColor, st.BorderColor, st.Top, st.Bottom)
	case *ast.WindowStatement:
		c.number(s, st.X1, st.Y1, st.X2, st.Y2)
	case *ast.GraphicsGetStatement:
		c.number(s, st.X1, st.Y1, st.X2, st.Y2)
		c.sprite(s, st.BasePos, st.ArrayVar)
	case *ast.GraphicsPutStatement:
		c.number(s, st.X, st.Y)
		c.sprite(s, st.BasePos, st.ArrayVar)
	}
}

// let checks an assignment, or a call: see Resolver.resolveSubCall.
func (c *checker) let(s *checkScope, st *ast.LetStatement) {
	if fc, ok := st.Value.(*ast.FunctionCall); ok {
		isCall := st.Name.TypeSuffix == "" && fc.Name == st.Name.Name && fc.BasePos == st.Name.BasePos
		if isCall || strings.HasPrefix(st.Name.Name, "_fn_") {
			c.functionCall(s, fc)
			return
		}
	}
	if name := strings.ToUpper(st.Name.Name + st.Name.TypeSuffix); name == "DATE$" || name == "TIME$" || name == "ERR" || name == "ERL" {
		t, _ := builtinVariable(name)
		c.assign(s, st.BasePos, t, st.Value)
		return
	}
	c.assign(s, st.BasePos, c.target(s, st.Name), st.Value)
}

func (c *checker) numberTarget(s *checkScope, e ast.Expression) valueType {
	return c.wantTarget(s, valueType{kind: numberKind}, e)
}

// increment checks INCR and DECR.
func (c *checker) increment(s *checkScope, v, amount ast.Expression) {
	t := c.numberTarget(s, v)
	c.number(s, amount)
	c.checkOverflow(s, t, amount)
}

func (c *checker) textTarget(s *checkScope, e ast.Expression) {
	c.wantTarget(s, valueType{kind: stringKind}, e)
}

func (c *checker) wantTarget(s *checkScope, want valueType, e ast.Expression) valueType {
	t := c.target(s, e)
	if conflict(t, want) {
		c.mismatch(e.Pos(), "%s variable is expected, not %s", want, t)
	}
	return t
}

// inputTargets checks the variables of READ, INPUT and LINE INPUT.
func (c *checker) inputTargets(s *checkScope, vars []ast.Expression, isText bool) {
	for _, v := range vars {
		if isText {
			c.textTarget(s, v)
		} else if t := c.target(s, v); t.kind == recordKind {
			c.mismatch(v.Pos(), "a number or string variable is expected, not %s", t)
		}
	}
}

// lset checks LSET and RSET. LSET can also copy the bytes of one record into
// another, of any TYPE.
func (c *checker) lset(s *checkScope, target, value ast.Expression, anyType bool) {
	if t := c.target(s, target); t.kind == recordKind {
		if v := c.expression(s, value); conflict(t, v) && !(anyType && v.kind == recordKind) {
			c.mismatch(value.Pos(), "%s is expected, not %s", t, v)
		}
		return
	} else if t.kind == numberKind {
		c.mismatch(target.Pos(), "a string variable is expected, not %s", t)
	}
	c.text(s, value)
}

// needVariable reports INPUT or READ without a variable.
func (c *checker) needVariable(pos ast.Position, vars []ast.Expression) {
	if len(vars) == 0 {
		c.errorf(pos, "a variable is expected")
	}
}

// sprite checks the array of GET and PUT for graphics.
func (c *checker) sprite(s *checkScope, pos ast.Position, e ast.Expression) {
	if e == nil {
		c.errorf(pos, "a numeric array is expected")
		return
	}
	var elem valueType
	if name := wholeArrayName(e); name == "" {
		elem = c.expression(s, e)
		if _, ok := e.(*ast.ArrayAccess); !ok && elem.kind != unknownKind {
			c.mismatch(e.Pos(), "a numeric array is expected")
			return
		}
	} else if a := c.array(s, name, false); a != nil {
		elem = a.elem
	} else {
		c.mismatch(e.Pos(), "%s is no array", name)
		return
	}
	if elem.kind == stringKind || elem.kind == recordKind {
		c.mismatch(e.Pos(), "a numeric array is expected")
	}
}

// arrayPart checks an array, or the element of it where the data start.
func (c *checker) arrayPart(s *checkScope, e ast.Expression) {
	if e != nil && wholeArrayName(e) == "" {
		c.expression(s, e)
	}
}

func (c *checker) selectCase(s *checkScope, st *ast.SelectCaseStatement) {
	test := c.expression(s, st.TestExpr)
	if test.kind == recordKind {
		c.mismatch(st.TestExpr.Pos(), "%s cannot be used as a value", test)
		test = valueType{}
	}
	for _, clause := range st.Cases {
		for _, cv := range clause.Values {
			for _, e := range []ast.Expression{cv.Value, cv.EndValue} {
				if e == nil {
					continue
				}
				if t := c.expression(s, e); conflict(t, test) {
					c.mismatch(e.Pos(), "CASE has %s, but SELECT CASE has %s", t, test)
				}
			}
		}
		c.statements(s, clause.Body)
	}
	c.statements(s, st.ElseBlock)
}
