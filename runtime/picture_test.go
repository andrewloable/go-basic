package runtime

import (
	"bytes"
	"testing"
)

// WindowPixels converts the picture again only after a change, and every change of
// the picture counts.
func TestWindowPixelsOnlyAfterChange(t *testing.T) {
	pretendWindow(t)
	show := func() []byte { pixels, _ := WindowPixels(640, 400); return bytes.Clone(pixels) }
	idle := func(name string) {
		t.Helper()
		show()
		pixels, _ := WindowPixels(640, 400)
		old := pixels[3]
		pixels[3] = 77 // stays if the picture is not converted again
		if again, changed := WindowPixels(640, 400); changed || &again[0] != &pixels[0] || again[3] != 77 {
			t.Errorf("%s: the picture is converted again without a change", name)
		}
		pixels[3] = old
		if n := testing.AllocsPerRun(10, func() { WindowPixels(640, 400) }); n != 0 {
			t.Errorf("%s: %v allocations without a change", name, n)
		}
	}
	changes := func(steps []struct {
		name string
		do   func()
	}) {
		t.Helper()
		for _, step := range steps {
			before := show()
			step.do()
			syncText()
			after, changed := WindowPixels(640, 400)
			if !changed || bytes.Equal(before, after) {
				t.Errorf("%s: the window shows the old picture", step.name)
			}
		}
	}
	type steps = []struct {
		name string
		do   func()
	}

	ScreenMode(9)
	idle("graphics")
	sprite := make([]int16, 100)
	changes(steps{
		{"PSET", func() { Pset(1, 1, 2) }},
		{"LINE", func() { DrawLine(0, 0, 100, 100, 3, "") }},
		{"CIRCLE", func() { Circle(200, 200, 50, 4, 0, 0, 1) }},
		{"PAINT", func() { Paint(200, 200, 5, 4) }},
		{"DRAW", func() { Draw("C2 BM300,300 U20") }},
		{"PUT", func() { GraphicsGet(195, 195, 204, 204, &sprite); GraphicsPut(300, 100, sprite, "PSET") }},
		{"PALETTE", func() { PaletteRemap(5, 63) }},
		{"PALETTE reset", PaletteReset},
		{"PRINT", func() { writeScreen("hello") }},
		{"scroll", func() { writeScreen("\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n\n") }},
		{"VIEW", func() { ViewPort(10, 10, 50, 50, 6, 7) }},
		{"CLS of the viewport", clearViewport},
		{"CLS", ClearScreen},
	})
	Pset(1, 1, 2)
	changes(steps{{"SCREEN", func() { ScreenMode(9) }}})

	ScreenMode(0)
	syncText()
	idle("text")
	changes(steps{
		{"PRINT in text mode", func() { writeScreen("hello") }},
		{"CLS in text mode", func() { TextBuf.Load().Clear() }},
		{"PRINT again", func() { writeScreen("x") }},
		{"SCREEN 0 to 9", func() { ScreenMode(9); Pset(1, 1, 2) }},
		{"SCREEN 9 to 0", func() { ScreenMode(0); writeScreen("y") }},
	})
	if got, changed := WindowPixels(320, 200); len(got) != 320*200*4 || !changed {
		t.Errorf("%d bytes after a change of the size", len(got))
	}
}
