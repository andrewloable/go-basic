package runtime

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

// Run these tests with -race.

// pretendWindow makes the runtime behave as if the graphics window were open,
// so that ScreenMode installs the text writer. It does not open a window.
func pretendWindow(t *testing.T) {
	headless := GraphicsHeadless
	GraphicsHeadless = false
	RegisterWindow(func(int, int, int) error { return nil })
	gfxWindowCreated.Store(true)
	t.Cleanup(func() {
		UninstallTextWriter()
		GraphicsHeadless = headless
		RegisterWindow(nil)
		gfxWindowCreated.Store(false)
		gfxTextMode.Store(false)
		gfxActive.Store(false)
		takeResize()
		TextBuf.Store(nil)
		ScreenMode(0)
	})
}

func TestTextWriterRace(t *testing.T) {
	pretendWindow(t)
	ScreenMode(9)
	for i := 0; i < 50; i++ {
		fmt.Println("x")
		ScreenMode(9)
	}
	UninstallTextWriter()
}

func TestTextWriterFlushesOnUninstall(t *testing.T) {
	pretendWindow(t)
	ScreenMode(9)
	for i := 1; i <= 1000; i++ {
		fmt.Printf("line %d\n", i)
	}
	UninstallTextWriter()

	tb := TextBuf.Load()
	var last strings.Builder
	for _, cell := range tb.Cells[tb.Rows-3] { // the cursor is in the row before the last
		last.WriteByte(cell.Char)
	}
	if got := strings.TrimSpace(last.String()); got != "line 1000" {
		t.Errorf("last line = %q, want %q", got, "line 1000")
	}
}

// whileReading runs body while another goroutine does what the window does.
func whileReading(body func()) {
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				Point(10, 10)
				framebufferPixels(64, 64)
				takeResize()
			}
		}
	}()
	defer wg.Wait()
	defer close(stop)
	body()
}

func TestDrawWhileReading(t *testing.T) {
	defer ScreenMode(0)
	whileReading(func() {
		for i := 0; i < 200; i++ {
			ScreenMode(9)
			Pset(10, 10, 3)
			DrawLine(0, 0, 20, 20, 4, "")
		}
	})
}

// Every statement that uses the framebuffer must lock it, while text and
// screen modes change too.
func TestAllDrawingWhileReading(t *testing.T) {
	pretendWindow(t)
	sprite := make([]int16, 200)
	whileReading(func() {
		for i := 0; i < 20; i++ {
			ScreenMode(13)
			fmt.Println("text")
			DrawLine(5, 5, 30, 30, 2, "B")
			DrawLine(5, 5, 30, 30, 2, "BF")
			Circle(10, 10, 5, 3, 0, 0, 1)
			Paint(10, 10, 4, 3)
			Draw("C5 U10 R10")
			GraphicsGet(0, 0, 15, 15, &sprite)
			GraphicsPut(4, 4, sprite, "XOR")
			Point(10, 10)
			PaletteRemap(1, 63)
			ViewPort(2, 2, 50, 50, 1, 2)
			for mode := -1; mode <= 2; mode++ {
				Cls(mode)
			}
			ClearScreen()
			ScreenMode(0)
			fmt.Println("text")
		}
	})
}

// A panic in a drawing statement can be trapped with ON ERROR: the program goes
// on, so the statement must not leave the framebuffer locked.
func TestPanicReleasesFramebuffer(t *testing.T) {
	defer ScreenMode(0)
	broken := func() { // the rows are missing, so that each access is a fault
		ScreenMode(9)
		CurrentScreen.Framebuffer = [][]byte{nil}
	}
	tests := map[string]func(){
		"CLS 2 with a negative row": func() {
			ScreenMode(9)
			CurrentScreen.TextTop, CurrentScreen.TextBottom = -5, 3
			Cls(2)
		},
		"text": func() {
			broken()
			gfxActive.Store(true)
			defer gfxActive.Store(false)
			NewTextBuffer(80, 25).PutChar('A')
		},
	}
	for name, stmt := range tests {
		t.Run(name, func(t *testing.T) {
			es := NewErrorState()
			trapped := 0
			es.SetHandler("H", func() int {
				trapped = es.Err()
				return ResumeNext
			})
			es.Trap(stmt)
			if trapped != 9 {
				t.Errorf("ERR = %d, want 9", trapped)
			}
			if !gfxMu.TryLock() {
				gfxMu.Unlock()
				t.Fatal("gfxMu is still locked")
			}
			gfxMu.Unlock()
		})
	}
}

func TestFilledBoxOutsideScreen(t *testing.T) {
	ScreenMode(13)
	defer ScreenMode(0)
	DrawLine(-32768, 190, 32767, 32767, 7, "BF")
	for _, p := range []struct{ x, y, want float64 }{{0, 189, 0}, {0, 190, 7}, {319, 199, 7}} {
		if got := Point(p.x, p.y); got != p.want {
			t.Errorf("Point(%v, %v) = %v, want %v", p.x, p.y, got, p.want)
		}
	}
}
