package runtime

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"runtime"
	goruntime "runtime"
	"strings"
	"testing"
	"time"
)

// rowPixels returns the number of pixels of each color in a text row.
func rowPixels(row int) map[byte]int {
	gfxMu.Lock()
	defer gfxMu.Unlock()
	count := map[byte]int{}
	charH := CurrentScreen.Height / TextBuf.Load().Rows
	for _, line := range CurrentScreen.Framebuffer[row*charH : (row+1)*charH] {
		for _, c := range line {
			count[c]++
		}
	}
	return count
}

// rowText returns the characters of a text row.
func rowText(row int) string {
	tb := TextBuf.Load()
	tb.mu.Lock()
	defer tb.mu.Unlock()
	var s strings.Builder
	for _, cell := range tb.Cells[row] {
		s.WriteByte(cell.Char)
	}
	return strings.TrimSpace(s.String())
}

// --- 1: text colors ---

func TestTextVisibleInEveryMode(t *testing.T) {
	for _, mode := range []int{1, 2, 7, 8, 9, 10, 11, 12, 13} {
		t.Run(fmt.Sprint(mode), func(t *testing.T) {
			pretendWindow(t)
			ScreenMode(mode)
			fmt.Print("HELLO")
			UninstallTextWriter() // waits for the text
			want := byte(min(15, CurrentScreen.Colors-1))
			if got := rowPixels(0); got[want] == 0 || len(got) != 2 {
				t.Errorf("pixels by color = %v, want colors 0 and %d", got, want)
			}
		})
	}
}

func TestTextColors(t *testing.T) {
	s := &Screen{Colors: 2}
	for _, tc := range [][4]byte{{7, 0, 1, 0}, {7, 1, 1, 0}, {0, 7, 0, 0}, {0, 1, 0, 1}, {1, 1, 1, 1}} {
		if fg, bg := s.textColors(tc[0], tc[1]); fg != tc[2] || bg != tc[3] {
			t.Errorf("textColors(%d, %d) = %d, %d, want %d, %d", tc[0], tc[1], fg, bg, tc[2], tc[3])
		}
	}
}

func TestMonoPaletteIsWhite(t *testing.T) {
	defer ScreenMode(0)
	for _, mode := range []int{2, 11} {
		ScreenMode(mode)
		if got := CurrentScreen.Palette[1]; got != (Color{255, 255, 255}) {
			t.Errorf("SCREEN %d: color 1 = %v, want white", mode, got)
		}
	}
}

// --- 2: scrolling ---

func TestScrollMovesPixels(t *testing.T) {
	pretendWindow(t)
	ScreenMode(9)
	Pset(300, 14, 5) // in the second text row
	for i := 1; i <= 24; i++ {
		fmt.Println("line", i)
	}
	UninstallTextWriter()
	if got := Point(300, 0); got != 5 {
		t.Errorf("Point(300, 0) = %v, want 5 from the row below", got)
	}
	if got := rowText(0); got != "line 2" {
		t.Errorf("first row = %q, want line 2", got)
	}
	if got := rowPixels(23); len(got) != 1 {
		t.Errorf("last row has pixels %v, want it empty", got)
	}
	if got := rowPixels(22); got[15] == 0 {
		t.Errorf("row of line 24 has pixels %v, want text", got)
	}
}

func TestViewPrintLimitsScrolling(t *testing.T) {
	pretendWindow(t)
	ScreenMode(9)
	fmt.Println("top")
	Locate(12, 1)
	fmt.Print("below")
	ViewPrint(5, 10)
	for i := 1; i <= 20; i++ {
		fmt.Println("line", i)
	}
	UninstallTextWriter()
	for row, want := range map[int]string{0: "top", 3: "", 4: "line 16", 8: "line 20", 9: "", 10: "", 11: "below"} {
		if got := rowText(row); got != want {
			t.Errorf("row %d = %q, want %q", row+1, got, want)
		}
		if got := rowPixels(row); (got[15] > 0) != (want != "") {
			t.Errorf("row %d has pixels %v, want text: %v", row+1, got, want != "")
		}
	}
}

func TestCls2MovesCursorToTextWindow(t *testing.T) {
	pretendWindow(t)
	ScreenMode(9)
	fmt.Print("top")
	ViewPrint(5, 10)
	fmt.Print("old\nold")
	Cls(2)
	fmt.Print("new")
	UninstallTextWriter()
	if rowText(0) != "top" || !strings.HasPrefix(rowText(4), "new") {
		t.Errorf("rows 1 and 5 = %q, %q, want top, new", rowText(0), rowText(4))
	}
}

// --- 3: polling ---

func TestTimeStrPollingPauses(t *testing.T) {
	start := time.Now()
	for i := 0; i < 50; i++ {
		TimeStr()
		DateStr()
	}
	if d := time.Since(start); d < 50*time.Millisecond {
		t.Errorf("100 calls took %v, want at least 50 ms", d)
	}
}

// --- 4: a child process that holds the output pipe ---

func TestUninstallDoesNotWaitForChild(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("needs a Unix shell; pipes have no deadline on Windows")
	}
	pretendWindow(t)
	ScreenMode(9)
	if err := Shell("sleep 4 &"); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 2000; i++ {
		fmt.Println("line", i)
	}
	start := time.Now()
	UninstallTextWriter()
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("UninstallTextWriter took %v", d)
	}
	if got := rowText(22); got != "line 2000" {
		t.Errorf("last line = %q, want line 2000", got)
	}
}

// --- 5: DRAW ---

func TestDrawEndPoints(t *testing.T) {
	defer ScreenMode(0)
	for _, tc := range []struct {
		cmd  string
		x, y int
	}{
		{"S4 R10", 110, 100},
		{"S8 R10", 120, 100},
		{"S2 R10", 105, 100},
		{"R10", 110, 100},
		{"A1 U10", 87, 100},
		{"A2 U10", 100, 110},
		{"A3 U10", 113, 100},
		{"TA90 U10", 87, 100},
		{"TA-90 U10", 114, 100},
		{"TA45 R100", 171, 48},
		{"TA90 A0 U10", 100, 90},
		{"A1 M+10,0", 100, 93},
		{"S8 M+10,-5", 120, 90},
		{"BM 50 , 60", 50, 60},
		{"B M 50,60 R 7", 57, 60},
		{"R 7", 107, 100},
		{"N R 7", 100, 100},
	} {
		ScreenMode(9)
		CurrentScreen.CursorX, CurrentScreen.CursorY = 100, 100
		Draw(tc.cmd)
		if x, y := CurrentScreen.CursorX, CurrentScreen.CursorY; x != tc.x || y != tc.y {
			t.Errorf("DRAW %q ends at (%d,%d), want (%d,%d)", tc.cmd, x, y, tc.x, tc.y)
		}
	}
	if code := raised(t, func() { Draw("TA361") }); code != 5 {
		t.Errorf("TA361: error %d, want 5", code)
	}
}

func TestDrawColorAndPaint(t *testing.T) {
	defer ScreenMode(0)
	ScreenMode(9)
	Draw("BM100,100 U10")
	wantPixel(t, 100, 95, 15)
	SetGraphicsColor(4, -1)
	Draw("BM120,100 U10")
	wantPixel(t, 120, 95, 4)
	Draw("BM200,200 C2 R20 D20 L20 U20 BF5 P 6 , 2")
	wantPixel(t, 210, 210, 6)
	wantPixel(t, 200, 210, 2)
	wantPixel(t, 199, 210, 0)
}

// --- 6: PLAY ---

func TestPlayFrequencies(t *testing.T) {
	for _, tc := range []struct {
		cmd  string
		want []float64
	}{
		{"O3 C", []float64{523.25}},
		{"O2 A", []float64{440}},
		{"A", []float64{1760}},
		{"N34", []float64{440}},
		{"N1 O0 C", []float64{65.41, 65.41}},
		{"N84 O6 B", []float64{7902.13, 7902.13}},
		{"N0", nil},
	} {
		tones, restore := installMockBackend(t)
		origSleep := sleepFn
		sleepFn = func(time.Duration) {}
		Play(tc.cmd)
		sleepFn = origSleep
		restore()
		if len(*tones) != len(tc.want) {
			t.Errorf("PLAY %q: %d tones, want %d", tc.cmd, len(*tones), len(tc.want))
			continue
		}
		for i, tone := range *tones {
			if math.Abs(tone.freq-tc.want[i]) > 0.01 {
				t.Errorf("PLAY %q: tone %d has %.2f Hz, want %.2f", tc.cmd, i, tone.freq, tc.want[i])
			}
		}
	}
}

func TestPlayKeepsState(t *testing.T) {
	tones, restore := installMockBackend(t)
	defer restore()
	rec := recordTiming(t)
	Play("O2 L8 T60 ML")
	SoundBackend = func(freq, dur float64) { *tones = append(*tones, capturedTone{freq, dur}) }
	Play("A")
	if len(*tones) != 1 || math.Abs((*tones)[0].freq-440) > 0.01 || math.Abs((*tones)[0].dur-0.5) > 1e-6 {
		t.Errorf("tones = %v, want 440 Hz for 0.5 s", *tones)
	}
	if math.Abs(rec.sleep-0.5) > 1e-6 {
		t.Errorf("waited %v s, want 0.5", rec.sleep)
	}
}

func TestPlayDotsAndRestNote(t *testing.T) {
	rec := recordTiming(t)
	Play("T120 L4 ML A.. N0")
	rec.check(t, 1, 0.5*9/4, 0.5*9/4+0.5)
}

// --- 7: CIRCLE ---

func TestCircleAspectExtents(t *testing.T) {
	defer ScreenMode(0)
	for _, tc := range []struct {
		aspect, start, end float64
		rx, ry             int
	}{{2, 0, 0, 25, 50}, {1, 0, 0, 50, 50}, {0.5, 0, 0, 50, 25}, {2, 0.001, 6.28, 25, 50}} {
		ScreenMode(9)
		Circle(100, 100, 50, 1, tc.start, tc.end, tc.aspect)
		rx, ry := 0, 0
		for y, row := range CurrentScreen.Framebuffer {
			for x, c := range row {
				if c != 0 {
					rx, ry = max(rx, x-100), max(ry, y-100)
				}
			}
		}
		if rx != tc.rx || ry != tc.ry {
			t.Errorf("aspect %v: radii %d and %d, want %d and %d", tc.aspect, rx, ry, tc.rx, tc.ry)
		}
	}
}

// --- 8: line style ---

func TestLineStyle(t *testing.T) {
	defer ScreenMode(0)
	pattern := func(x, y, dx, dy, n int) string {
		var s strings.Builder
		for i := range n {
			s.WriteByte('0' + CurrentScreen.Framebuffer[y+i*dy][x+i*dx])
		}
		return s.String()
	}
	ScreenMode(9)
	DrawLine(0, 0, 20, 0, 1, "", 0xF0F0)
	if got, want := pattern(0, 0, 1, 0, 22), "0111100001111000011110"; got != want {
		t.Errorf("line  %s, want %s", got, want)
	}
	DrawLine(100, 100, 117, 109, 1, "B", -0x0F10) // &HF0F0
	if got, want := pattern(100, 100, 1, 0, 18), "111100001111000011"; got != want {
		t.Errorf("top   %s, want %s", got, want)
	}
	if got, want := pattern(117, 100, 0, 1, 10), "1000111101"; got != want {
		t.Errorf("right %s, want %s", got, want)
	}
	DrawLine(200, 200, 210, 210, 1, "BF", 0)
	wantPixel(t, 205, 205, 1)
}

// --- 10: palette ---

func TestPaletteValues(t *testing.T) {
	defer ScreenMode(0)
	for _, mode := range []int{12, 13} {
		ScreenMode(mode)
		original := CurrentScreen.Palette[1]
		PaletteRemap(1, 63+256*21+65536*42)
		if got := CurrentScreen.Palette[1]; got != (Color{255, 85, 170}) {
			t.Errorf("SCREEN %d: %v, want {255 85 170}", mode, got)
		}
		if code := raised(t, func() { PaletteRemap(1, 64) }); code != 5 {
			t.Errorf("SCREEN %d: red 64: error %d, want 5", mode, code)
		}
		PaletteReset()
		if got := CurrentScreen.Palette[1]; got != original {
			t.Errorf("SCREEN %d after reset: %v, want %v", mode, got, original)
		}
	}
	ScreenMode(9)
	PaletteRemap(1, 63)
	if got := CurrentScreen.Palette[1]; got != (Color{255, 255, 255}) {
		t.Errorf("SCREEN 9: %v, want white", got)
	}
	// The colors of an EGA card: 1 to 6 are normal, 20 is brown, 46 is tan, 56 is gray.
	for ega, want := range map[int]Color{
		1: {0, 0, 170}, 2: {0, 170, 0}, 4: {170, 0, 0}, 7: {170, 170, 170}, 20: {170, 85, 0},
		36: {255, 0, 0}, 46: {255, 170, 85}, 54: {255, 255, 0}, 56: {85, 85, 85},
	} {
		PaletteRemap(1, ega)
		if got := CurrentScreen.Palette[1]; got != want {
			t.Errorf("SCREEN 9: PALETTE 1, %d: %v, want %v", ega, got, want)
		}
	}
	ScreenMode(7)
	PaletteRemap(1, 8)
	if got := CurrentScreen.Palette[1]; got != (Color{85, 85, 85}) {
		t.Errorf("SCREEN 7: PALETTE 1, 8: %v, want gray", got)
	}
}

// The letters are complete in every height of the text rows.
func TestFontHeights(t *testing.T) {
	const e = ".#####../##...##./#######./##....../##....../##...##./.#####../"
	const row = "......../"
	for height, want := range map[int]string{
		8:  row + row + ".####.../##..##../######../##....../.####.../" + row,
		14: strings.Repeat(row, 4) + e + strings.Repeat(row, 3),
		16: strings.Repeat(row, 5) + e + strings.Repeat(row, 4),
	} {
		fb := make([][]byte, height)
		for y := range fb {
			fb[y] = make([]byte, 8)
		}
		DrawCharToFramebuffer(fb, 8, height, 0, 0, height, 'e', 1, 0)
		got := ""
		for _, line := range fb {
			for _, c := range line {
				got += string(".#"[c])
			}
			got += "/"
		}
		if got != want {
			t.Errorf("height %d:\n%s\nwant\n%s", height, strings.ReplaceAll(got, "/", "\n"), strings.ReplaceAll(want, "/", "\n"))
		}
	}
	// Every mode uses one of these heights.
	pretendWindow(t)
	for _, mode := range []int{1, 2, 7, 8, 9, 11, 12, 13} {
		ScreenMode(mode)
		if h := CurrentScreen.Height / TextBuf.Load().Rows; h != 8 && h != 14 && h != 16 {
			t.Errorf("SCREEN %d: text rows of %d pixels", mode, h)
		}
	}
}

// --- 11: errors and colors ---

func TestGetViewErrors(t *testing.T) {
	defer ScreenMode(0)
	ScreenMode(9)
	small, exact := []int16{1, 2, 3}, make([]int16, 34) // 4 + 16 rows * 4 planes * 1 byte
	for name, tc := range map[string]struct {
		f    func()
		want int
	}{
		"GET small":   {func() { GraphicsGet(0, 0, 7, 15, &small) }, 5},
		"GET exact":   {func() { GraphicsGet(0, 0, 7, 15, &exact) }, 0},
		"VIEW left":   {func() { ViewPort(-1, 0, 10, 10, -1, -1) }, 5},
		"VIEW right":  {func() { ViewPortScreen(0, 0, 640, 10, -1, -1) }, 5},
		"VIEW bottom": {func() { ViewPort(0, 0, 10, 350, -1, -1) }, 5},
		"VIEW full":   {func() { ViewPort(0, 0, 639, 349, -1, -1) }, 0},
	} {
		if code := raised(t, tc.f); code != tc.want {
			t.Errorf("%s: error %d, want %d", name, code, tc.want)
		}
	}
	if len(small) != 3 || small[0] != 1 {
		t.Errorf("GET changed the small array: %v", small)
	}
}

func TestSpriteMultiOrder(t *testing.T) {
	defer ScreenMode(0)
	ScreenMode(9)
	Pset(0, 0, 9)
	arr := make([][]int16, 3) // DIM A(2, 4)
	for i := range arr {
		arr[i] = make([]int16, 5)
	}
	arr[2][4] = 77
	GraphicsGetMulti[int16](0, 0, 0, 0, arr, 1, 2) // 8 bytes: A(1,2) A(2,2) A(0,3) A(1,3)
	if arr[1][2] != 1 || arr[2][2] != 1 || arr[0][3] != 0x80 || arr[2][4] != 77 {
		t.Errorf("array = %v", arr)
	}
	GraphicsPutMulti[int16](50, 50, arr, "PSET", 1, 2)
	wantPixel(t, 50, 50, 9)
	if code := raised(t, func() { GraphicsPutMulti[int16](0, 0, arr, "PSET", 3, 0) }); code != 9 {
		t.Errorf("subscript 3: error %d, want 9", code)
	}
}

// --- 12: BEEP and mute ---

func TestBeep(t *testing.T) {
	rec := recordTiming(t)
	Beep() // headless
	rec.check(t, 1, 0.25, 0.25)
	pretendWindow(t)
	ScreenMode(9)
	Beep()
	UninstallTextWriter()
	rec.check(t, 2, 0.5, 0.5)
	if got := rowPixels(0); len(got) != 1 {
		t.Errorf("BEEP drew %v", got)
	}
}

func TestHeadlessIsMute(t *testing.T) {
	played, waited := 0, 0
	soundPlayed = false
	RegisterSound(func([]byte, int) { played++ }, func() { waited++ })
	defer RegisterSound(nil, nil)
	playTone(440, 0.01)
	if played != 0 {
		t.Error("playTone made a sound in headless mode")
	}
	if WaitSound(); waited != 0 {
		t.Error("WaitSound waits without a tone")
	}
	GraphicsHeadless = false
	defer func() { GraphicsHeadless = true }()
	playTone(440, 0.01)
	if played != 1 {
		t.Errorf("%d tones, want 1", played)
	}
	if WaitSound(); waited != 1 {
		t.Error("WaitSound does not wait for the tone")
	}
	soundPlayed = false
}

// --- 13: INPUT and errors of the window ---

func TestBackspaceRemovesCharacter(t *testing.T) {
	pretendWindow(t)
	ScreenMode(9)
	for _, k := range []string{"a", "é", "\x08", "b", "\r"} {
		WindowKey(k)
	}
	if got := graphicsReadLine(true); got != "ab" {
		t.Errorf("line = %q, want ab", got)
	}
	UninstallTextWriter()
	if got := rowText(0); got != "ab" {
		t.Errorf("screen shows %q, want ab", got)
	}
}

// Backspace from row 24 back to row 25, over a Tab, and in the first row.
func TestBackspaceInWindow(t *testing.T) {
	pretendWindow(t)
	ScreenMode(9)
	Locate(25, 79)
	for _, k := range []string{"a", "b", "c", "\x08", "\x08", "\x08", "x", "\r"} {
		WindowKey(k)
	}
	if got := graphicsReadLine(false); got != "x" {
		t.Errorf("line = %q, want x", got)
	}
	Locate(1, 1)
	for _, k := range []string{"a", "\t", "b", "\x08", "\x08", "c", "\r"} {
		WindowKey(k)
	}
	_ = graphicsReadLine(false)
	command := "echo; printf abc"
	if runtime.GOOS == "windows" {
		command = "echo.& <nul set /p =abc& ver >nul"
	}
	if err := Shell(command); err != nil {
		t.Error(err)
	}
	if Out.Row() != 2 || Out.Pos() != 4 {
		t.Errorf("after SHELL: row %d, column %d", Out.Row(), Out.Pos())
	}
	UninstallTextWriter()
	if got := rowText(24); strings.TrimSpace(got) != "x" {
		t.Errorf("row 25 shows %q", got)
	}
	if got := rowText(0); got != "ac" {
		t.Errorf("row 1 shows %q", got)
	}
}

func TestWindowErrorEndsProgram(t *testing.T) {
	if os.Getenv("GOBASIC_TEST_WINDOW_ERROR") == "1" {
		RegisterWindow(func(int, int, int) error { return errors.New("no display") })
		startGraphicsWindow(gfxStartRequest{width: 320, height: 200, mode: 13, ready: make(chan struct{})})
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestWindowErrorEndsProgram$")
	cmd.Env = append(os.Environ(), "GOBASIC_TEST_WINDOW_ERROR=1")
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	text, _ := io.ReadAll(stderr)
	cmd.Wait()
	if code := cmd.ProcessState.ExitCode(); code != 1 || !strings.Contains(string(text), "no display") {
		t.Errorf("exit code %d, stderr %q, want 1 and the error", code, text)
	}
}
