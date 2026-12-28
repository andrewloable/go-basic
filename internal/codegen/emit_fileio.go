package codegen

import (
	"fmt"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// Runtime errors
// ---------------------------------------------------------------------------

// emitRaise emits the code that raises the BASIC error with the number code (a
// Go int expression). Every statement that can fail goes through it. In a
// program with ON ERROR GOTO, errState.Trap around the statement gives the error
// to the handler; see emit_onerror.go.
func (g *CodeGenerator) emitRaise(code string) {
	if g.handlers != nil {
		g.writeLinef("rt.Raise(%s)", code)
		return
	}
	g.needErrState = true
	g.writeLinef("panic(errState.TriggerError(%s, 0))", code)
}

// emitErrCheck emits the test of the Go variable err_ after a call.
func (g *CodeGenerator) emitErrCheck() { g.emitErrIf("err_ != nil") }

// emitChecked emits a call that returns only an error, and its test.
func (g *CodeGenerator) emitChecked(call string) {
	g.emitErrIf("err_ := " + call + "; err_ != nil")
}

func (g *CodeGenerator) emitErrIf(cond string) {
	g.writeLinef("if %s {", cond)
	g.indent++
	g.emitRaise("rt.ErrorCode(err_)")
	g.indent--
	g.writeLine("}")
}

// ---------------------------------------------------------------------------
// OPEN / CLOSE
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitOpen(s *ast.OpenStatement) {
	g.needFileManager = true
	filename := g.value(s.Filename)
	fileNum := g.intExpr(s.FileNum)
	mode := strings.ToUpper(s.Mode)
	modeConst := "rt.FileModeInput"
	switch mode {
	case "INPUT":
		modeConst = "rt.FileModeInput"
	case "OUTPUT":
		modeConst = "rt.FileModeOutput"
	case "APPEND":
		modeConst = "rt.FileModeAppend"
	case "RANDOM", "": // OPEN without FOR is random access
		modeConst = "rt.FileModeRandom"
	case "BINARY":
		modeConst = "rt.FileModeBinary"
	}
	if s.ModeExpr != nil {
		g.writeLine("{")
		g.indent++
		g.writeLinef("mode_ := rt.OpenMode(string(%s))", g.value(s.ModeExpr)) // before the number and the name
		modeConst = "mode_"
		defer func() {
			g.indent--
			g.writeLine("}")
		}()
	}
	recLen := "int(0)"
	if s.RecLen != nil {
		recLen = "rt.RecNum(" + g.intExpr(s.RecLen) + ")" // LEN = 0 is an error
	}
	access := ""
	if s.Access != "" {
		access = fmt.Sprintf(", %q", s.Access)
	}
	name, num := s.Filename.Pos(), s.FileNum.Pos()
	if g.hasCall(s) && (name.Line < num.Line || name.Line == num.Line && name.Column < num.Column) {
		// Not OPEN "O", 1, A$: the name comes first.
		g.writeLine("{")
		g.indent++
		g.writeLinef("name_ := string(%s)", filename)
		filename = "name_"
		defer func() {
			g.indent--
			g.writeLine("}")
		}()
	}
	g.emitChecked(fmt.Sprintf("fm.FileOpen(%s, string(%s), %s, %s%s)", fileNum, filename, modeConst, recLen, access))
}

func (g *CodeGenerator) emitClose(s *ast.CloseStatement) {
	g.needFileManager = true
	if len(s.FileNums) == 0 {
		g.emitChecked("fm.FileCloseAll()")
	} else {
		for _, f := range s.FileNums {
			num := g.intExpr(f)
			g.emitChecked(fmt.Sprintf("fm.FileCloseIfOpen(%s)", num))
		}
	}
}

// ---------------------------------------------------------------------------
// File I/O: PRINT#, INPUT#, WRITE#, FIELD, LSET, RSET, PUT, GET, SEEK
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitFilePrint(s *ast.FilePrintStatement) {
	g.needFileManager = true
	fileNum := g.intExpr(s.FileNum)

	// PUT$ filenum, data$ — binary file put
	if s.IsBinaryPut && len(s.Expressions) > 0 {
		data := g.value(s.Expressions[0])
		g.emitChecked(fmt.Sprintf("fm.BinaryPutCur(%s, string(%s))", fileNum, data))
		return
	}

	g.writeLine("{")
	g.indent++
	g.writeLinef("out_, err_ := fm.Printer(%s)", fileNum)
	g.emitErrCheck()
	g.emitPrintItems("out_", s.Format, s.Expressions, s.Separators, s.HasTrailingSep)
	g.emitChecked("out_.Flush()")
	g.indent--
	g.writeLine("}")
}

func (g *CodeGenerator) emitFileInput(s *ast.FileInputStatement) {
	g.needFileManager = true
	fileNum := g.intExpr(s.FileNum)

	// GET$ filenum, length, var$ — binary file get
	if s.IsBinaryGet && len(s.Variables) >= 2 {
		length := g.intExpr(s.Variables[0])
		varName := g.emitExpr(s.Variables[1])
		g.writeLine("{")
		g.indent++
		g.writeLinef("val_, err_ := fm.BinaryGetCur(%s, %s)", fileNum, length)
		g.emitErrCheck()
		g.writeLinef("%s = %s", varName, g.fixValue(s.Variables[1], "val_"))
		g.indent--
		g.writeLine("}")
		return
	}

	if _, constant := intLiteral(s.FileNum); !constant && len(s.Variables) > 1 {
		g.writeLine("{")
		g.indent++
		g.writeLinef("num_ := %s", fileNum) // INPUT #N, N, A
		fileNum = "num_"
		defer func() {
			g.indent--
			g.writeLine("}")
		}()
	}
	for _, v := range s.Variables {
		varName := g.emitExpr(v)
		if s.IsLineInput {
			g.writeLine("{")
			g.indent++
			g.writeLinef("val_, err_ := fm.FileLineInput(%s)", fileNum)
			g.emitErrCheck()
			// Determine if the variable is a string type
			if g.isStringExpr(v) {
				g.writeLinef("%s = %s", varName, g.fixValue(v, "val_"))
			} else {
				g.writeLinef("%s = %s", varName, g.convertTo(g.goTypeForExpr(v), "rt.Val(val_)", nil))
			}
			g.indent--
			g.writeLine("}")
		} else {
			g.writeLine("{")
			g.indent++
			method := "FileInputNumber"
			if g.isStringExpr(v) {
				method = "FileInput"
			}
			g.writeLinef("val_, err_ := fm.%s(%s)", method, fileNum)
			g.emitErrCheck()
			if g.isStringExpr(v) {
				g.writeLinef("%s = %s", varName, g.fixValue(v, "val_"))
			} else {
				g.writeLinef("%s = %s", varName, g.convertTo(g.goTypeForExpr(v), "rt.Val(val_)", nil)) // Val knows 1D+20
			}
			g.indent--
			g.writeLine("}")
		}
	}
}

func (g *CodeGenerator) emitFileWrite(s *ast.FileWriteStatement) {
	g.needFileManager = true
	fileNum := g.intExpr(s.FileNum)

	parts := make([]string, 0, len(s.Expressions))
	for _, expr := range s.Expressions {
		parts = append(parts, g.emitPrintable(expr))
	}

	if len(parts) == 0 {
		g.emitChecked(fmt.Sprintf("fm.FileWrite(%s)", fileNum))
	} else {
		g.emitChecked(fmt.Sprintf("fm.FileWrite(%s, %s)", fileNum, strings.Join(parts, ", ")))
	}
}

func (g *CodeGenerator) emitField(s *ast.FieldStatement) {
	g.needFileManager = true
	fileNum := g.intExpr(s.FileNum)

	defs := make([]string, 0, len(s.Fields))
	for _, f := range s.Fields {
		length := g.intExpr(f.Length)
		ref := g.emitRef(f.BasePos, targetOr(f.Target, f.VarName))
		// Strip the $ suffix from the variable name for the field name
		fieldName := strings.TrimSuffix(f.VarName, "$")
		defs = append(defs, fmt.Sprintf("{Name: %q, Length: %s, Var: %s}", fieldName, length, ref))
	}
	g.emitChecked(fmt.Sprintf("fm.Field(%s, []rt.FieldDef{%s})", fileNum, strings.Join(defs, ", ")))
}

func (g *CodeGenerator) emitLset(s *ast.LsetStatement) {
	g.emitJustify("Lset", s.BasePos, targetOr(s.Target, s.Variable), s.Value)
}

func (g *CodeGenerator) emitRset(s *ast.RsetStatement) {
	g.emitJustify("Rset", s.BasePos, targetOr(s.Target, s.Variable), s.Value)
}

// emitJustify emits LSET and RSET. The runtime knows from the address whether
// the variable is a FIELD variable; if not, it is justified within its length.
func (g *CodeGenerator) emitJustify(fn string, pos ast.Position, target, value ast.Expression) {
	g.needFileManager = true
	ref := g.emitRef(pos, target)
	val := g.value(value)
	if g.isRecordCopy(pos, g.goTypeForExpr(target), value) { // LSET P = Q
		g.writeLinef("*(%s) = %s", ref, val)
		return
	}
	if _, length := g.declaredType(target); length != nil {
		g.writeLinef("*(%s) = rt.%sStr(rt.Space(%s), string(%s))", ref, fn, g.intExpr(length), val)
		return
	}
	g.writeLinef("fm.%sVar(%s, string(%s))", fn, ref, val)
}

// emitRecNum emits the record number of PUT and GET; 0 is the next record.
func (g *CodeGenerator) emitRecNum(rec ast.Expression) string {
	if rec == nil {
		return "0"
	}
	return fmt.Sprintf("rt.RecNum(%s)", g.intExpr(rec))
}

func (g *CodeGenerator) emitPut(s *ast.PutStatement) {
	g.needFileManager = true
	args := fmt.Sprintf("%s, %s", g.intExpr(s.FileNum), g.emitRecNum(s.RecordOrPos))
	if s.Variable != nil {
		g.emitTransfer("PutVar", args, s.BasePos, s.Variable)
		return
	}
	g.emitChecked("fm.RandomPut(" + args + ")")
}

// emitGet emits GET. Without a variable the runtime refreshes the FIELD
// variables of the file itself.
func (g *CodeGenerator) emitGet(s *ast.GetStatement) {
	g.needFileManager = true
	args := fmt.Sprintf("%s, %s", g.intExpr(s.FileNum), g.emitRecNum(s.RecordOrPos))
	if s.Variable != nil {
		g.emitTransfer("GetVar", args, s.BasePos, s.Variable)
		return
	}
	g.emitChecked("fm.RandomGet(" + args + ")")
}

func (g *CodeGenerator) emitSeek(s *ast.SeekStatement) {
	g.needFileManager = true
	fileNum := g.intExpr(s.FileNum)
	pos := g.intExpr(s.Position)
	g.emitChecked(fmt.Sprintf("fm.FileSeek(%s, int64(%s))", fileNum, pos))
}
