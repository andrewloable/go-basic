package vm

import (
	"strings"

	"github.com/loabletech/go-basic/internal/ast"
	"github.com/loabletech/go-basic/internal/runtime"
)

// ---------------------------------------------------------------------------
// INPUT and LINE INPUT from the keyboard
// ---------------------------------------------------------------------------

func (c *Compiler) compileInput(s *ast.ReadStatement) {
	line := s.Pos().Line
	text := s.Prompt
	if !s.IsLineInput && !s.NoQuestion {
		text += "? "
	}
	prompt := int32(-1)
	if text != "" {
		prompt = c.addConstant(StringVal(text))
	}
	if s.StayOnLine {
		prompt = c.addConstant(StringVal(text)) | inputStay
	}

	if s.IsLineInput {
		if len(s.Variables) != 1 || !c.isStringTarget(s.Variables[0]) {
			c.addError("LINE INPUT requires a string variable at line %d", line)
			return
		}
		c.compileStoreTo(s.Variables[0], "LINE INPUT", line, func() { c.emit(OpInput, prompt, line) })
		return
	}

	// The VM checks the whole line before the first variable is changed.
	var types strings.Builder
	for _, v := range s.Variables {
		if c.isStringTarget(v) {
			types.WriteByte('$')
		} else {
			types.WriteByte('#')
		}
	}
	c.emit(OpPush, c.addConstant(StringVal(types.String())), line)
	c.emit(OpInputFields, prompt, line)
	for _, v := range s.Variables {
		c.compileStoreTo(v, "INPUT", line, func() { c.emit(OpInputField, 0, line) })
	}
}

// ---------------------------------------------------------------------------
// Files
// ---------------------------------------------------------------------------

var fileModes = map[string]runtime.FileMode{
	"INPUT":  runtime.FileModeInput,
	"OUTPUT": runtime.FileModeOutput,
	"APPEND": runtime.FileModeAppend,
	"RANDOM": runtime.FileModeRandom,
	"BINARY": runtime.FileModeBinary,
	"":       runtime.FileModeRandom,
}

func (c *Compiler) compileOpen(s *ast.OpenStatement) {
	line := s.Pos().Line
	mode, ok := fileModes[strings.ToUpper(s.Mode)]
	if !ok {
		c.addError("unknown file mode %s at line %d", s.Mode, line)
		return
	}
	c.compileExpression(s.Filename)
	c.compileExpression(s.FileNum)
	if s.RecLen != nil {
		c.compileExpression(s.RecLen)
	} else {
		c.emit(OpPush, c.addConstant(IntVal(0)), line)
	}
	c.emit(OpOpen, int32(mode), line)
}

func (c *Compiler) compileClose(s *ast.CloseStatement) {
	line := s.Pos().Line
	if len(s.FileNums) == 0 {
		c.emit(OpClose, -1, line)
		return
	}
	for _, num := range s.FileNums {
		c.compileExpression(num)
		c.emit(OpClose, 0, line)
	}
}

// compileFilePrint pushes the file number, the values and a string with their
// layout: 'U' and the format as first value for USING; otherwise a blank and for
// each value its kind and its separator (a blank for none). A line end is last,
// unless the statement ends with a separator.
func (c *Compiler) compileFilePrint(s *ast.FilePrintStatement) {
	line := s.Pos().Line
	c.compileExpression(s.FileNum)
	if s.IsBinaryPut && len(s.Expressions) > 0 {
		c.compileExpression(s.Expressions[0])
		c.emit(OpBuiltin, int32(builtinBinaryPut), line)
		return
	}
	count := len(s.Expressions)
	layout := []byte{' '}
	if s.Format != nil {
		layout[0] = 'U'
		c.compileExpression(s.Format)
		count++
	}
	for i, expr := range s.Expressions {
		if s.Format != nil {
			c.compileExpression(expr)
			continue
		}
		sep := byte(' ')
		if i < len(s.Separators) && s.Separators[i] != "" {
			sep = s.Separators[i][0]
		}
		layout = append(layout, c.compilePrintItem(expr), sep)
	}
	if !s.HasTrailingSep {
		layout = append(layout, '\n')
	}
	c.emit(OpPush, c.addConstant(StringVal(string(layout))), line)
	c.emit(OpFilePrint, int32(count), line)
}

func (c *Compiler) compileFileWrite(s *ast.FileWriteStatement) {
	c.compileExpression(s.FileNum)
	for _, expr := range s.Expressions {
		c.compileExpression(expr)
	}
	c.emit(OpFileWrite, int32(len(s.Expressions)), s.Pos().Line)
}

func (c *Compiler) compileFileInput(s *ast.FileInputStatement) {
	line := s.Pos().Line
	if s.IsBinaryGet && len(s.Variables) >= 2 { // length, variable
		c.compileStoreTo(s.Variables[1], "GET$", line, func() {
			c.compileExpression(s.FileNum)
			c.compileExpression(s.Variables[0])
			c.emit(OpBuiltin, int32(builtinBinaryGet), line)
		})
		return
	}
	stmt, wholeLine := "INPUT#", int32(0)
	if s.IsLineInput {
		stmt, wholeLine = "LINE INPUT#", 1
		if len(s.Variables) != 1 || !c.isStringTarget(s.Variables[0]) {
			c.addError("LINE INPUT# requires a string variable at line %d", line)
			return
		}
	}
	num := c.newTemp("file")
	c.compileExpression(s.FileNum)
	c.emit(OpStore, num, line)
	for _, v := range s.Variables {
		isStr := c.isStringTarget(v)
		c.compileStoreTo(v, stmt, line, func() {
			c.emit(OpLoad, num, line)
			kind := wholeLine
			if !isStr {
				kind = 2 // a number
			}
			c.emit(OpFileInput, kind, line)
			c.emitParse(isStr, line)
		})
	}
}
