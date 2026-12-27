package codegen

import (
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// deviceUse reports whether the program can use the graphics window and the
// sound. Only then the generated code imports runtime/window and runtime/sound:
// with the window a program does not start without a display, and both make it
// larger and need C libraries on Linux.
//
// A new graphics or sound statement must be added here. Without the import the
// program runs, but shows no window or is silent. LOCATE, COLOR, CLS and
// VIEW PRINT are missing on purpose: they also work on the terminal, and in a
// window only after SCREEN.
func deviceUse(program *ast.Program) (window, sound bool) {
	beep := false // without a window it only rings the bell of the terminal
	walkNodes(program.Statements, func(node any) bool {
		switch n := node.(type) {
		case *ast.ScreenStatement:
			// SCREEN 0 alone, as many text programs have it, opens no window.
			zero, ok := n.Mode.(*ast.NumberLiteral)
			window = window || n.Mode != nil && !(ok && zero.Value == 0)
		case *ast.PsetStatement, *ast.LineStmt, *ast.CircleStmt, *ast.PaintStmt, *ast.DrawStmt,
			*ast.PaletteStatement, *ast.WindowStatement, *ast.GraphicsGetStatement, *ast.GraphicsPutStatement:
			window = true
		case *ast.ViewStatement:
			window = window || !n.IsPrint
		case *ast.FunctionCall:
			switch strings.ToUpper(n.Name) {
			case "POINT", "PMAP":
				window = true
			}
		case *ast.SoundStatement, *ast.PlayStatement:
			sound = true
		case *ast.BeepStatement:
			beep = true
		}
		return true
	})
	return window, sound || beep && window
}
