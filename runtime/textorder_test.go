package runtime

import (
	"fmt"
	goruntime "runtime"
	"testing"
)

// PRINT and the statements that change the screen directly take effect in
// program order, and are complete when the statement ends.
func TestPrintClsPrintOrder(t *testing.T) {
	for _, mode := range []int{9, 13, 0} {
		t.Run(fmt.Sprint(mode), func(t *testing.T) {
			pretendWindow(t)
			ScreenMode(mode)
			for i := range 200 {
				Out.Item("first text")
				Out.Newline()
				Cls(-1)
				Out.Item(fmt.Sprint("B", i))
				if got, want := rowText(0), fmt.Sprint("B", i); got != want {
					t.Fatalf("round %d: first row = %q, want %q", i, got, want)
				}
				if got := rowText(1); got != "" {
					t.Fatalf("round %d: second row = %q, want it empty", i, got)
				}
				Cls(0)
			}
		})
	}
}

func TestPrintAndDrawingOrder(t *testing.T) {
	pretendWindow(t)
	ScreenMode(9)
	for i := range 200 {
		Locate(1, 1)
		Out.Item("\xdb\xdb")
		if got := Point(3, 3); got != 15 {
			t.Fatalf("round %d: Point = %v after PRINT, want 15", i, got)
		}
		DrawLine(0, 0, 20, 13, 2, "BF")
		if got := Point(3, 3); got != 2 {
			t.Fatalf("round %d: Point = %v after LINE, want 2", i, got)
		}
	}
}

// Text of other writers of os.Stdout goes through the pipe and keeps its place.
func TestOtherWritersKeepOrder(t *testing.T) {
	pretendWindow(t)
	ScreenMode(9)
	for i := range 200 {
		fmt.Print("other")
		Cls(-1)
		if got := rowText(0); got != "" {
			t.Fatalf("round %d: first row = %q after CLS, want it empty", i, got)
		}
	}
	if goruntime.GOOS == "windows" {
		return
	}
	if err := Shell("echo child"); err != nil {
		t.Fatal(err)
	}
	Out.Item("parent")
	if rowText(0) != "child" || rowText(1) != "parent" {
		t.Errorf("rows = %q, %q, want child, parent", rowText(0), rowText(1))
	}
}

// An escape sequence can arrive in two parts.
func TestSplitEscapeSequence(t *testing.T) {
	const text = "ab\033[3;5Hcd\033[31;44me\033[2Af"
	for split := range len(text) + 1 {
		tw := &textWriter{buf: NewTextBuffer(80, 25)}
		for _, part := range []string{text[:split], text[split:]} {
			if n, err := tw.Write([]byte(part)); n != len(part) || err != nil {
				t.Errorf("split at %d: Write = %d, %v, want %d", split, n, err, len(part))
			}
		}
		tw.flush()
		for row, want := range []string{"ab     f", "", "    cde"} {
			got := ""
			for _, cell := range tw.buf.Cells[row][:len(want)+3] {
				got += string(rune(cell.Char))
			}
			if got != want+"   " {
				t.Errorf("split at %d: row %d = %q, want %q", split, row+1, got, want)
			}
		}
		if c := tw.buf.Cells[2][6]; c.Fg != 4 || c.Bg != 1 {
			t.Errorf("split at %d: colors %d, %d, want 4, 1", split, c.Fg, c.Bg)
		}
	}
}

// A sequence that never ends is text: when another one starts, and at the end
// of the program.
func TestUnfinishedEscapeSequence(t *testing.T) {
	pretendWindow(t)
	ScreenMode(9)
	Out.Item("\033[1")
	Locate(2, 1)
	Out.Item("\033[2\033[3;1Hx\033")
	fmt.Print("\033[4;1Hy\033[")
	UninstallTextWriter()
	for row, want := range []string{"\033[1", "\033[2", "x\033", "y\033["} {
		if got := rowText(row); got != want {
			t.Errorf("row %d = %q, want %q", row+1, got, want)
		}
	}
}

func TestPaletteUsing(t *testing.T) {
	defer ScreenMode(0)
	ScreenMode(9)
	arr := make([]int16, 16)
	for i := range arr {
		arr[i] = -1
	}
	arr[1] = 63
	before := append([]Color(nil), CurrentScreen.Palette...)
	PaletteUsing(arr)
	for i, got := range CurrentScreen.Palette {
		want := before[i]
		if i == 1 {
			want = Color{255, 255, 255}
		}
		if got != want {
			t.Errorf("color %d = %v, want %v", i, got, want)
		}
	}
	if code := raised(t, func() { PaletteUsing(arr[1:]) }); code != 5 {
		t.Errorf("15 elements: error %d, want 5", code)
	}
	ScreenMode(13)
	long := make([]int32, 256)
	long[255] = 63 + 65536*63
	PaletteUsing(long)
	if got := CurrentScreen.Palette[255]; got != (Color{255, 0, 255}) {
		t.Errorf("color 255 = %v, want magenta", got)
	}
}
