package window

import "github.com/hajimehoshi/ebiten/v2"

// DrawFinalScreen implements ebiten.FinalScreenDrawer. It gives the picture of every
// SCREEN mode the shape 4:3, as on an old monitor, and scales it with the
// nearest-neighbor filter, for the look of large pixels.
func (g *graphicsWindow) DrawFinalScreen(screen ebiten.FinalScreen, offscreen *ebiten.Image, _ ebiten.GeoM) {
	outside, inside := screen.Bounds().Size(), offscreen.Bounds().Size()
	x, y, w, h := fit(outside.X, outside.Y)
	var op ebiten.DrawImageOptions
	op.GeoM.Scale(float64(w)/float64(inside.X), float64(h)/float64(inside.Y))
	op.GeoM.Translate(float64(x), float64(y))
	screen.DrawImage(offscreen, &op)
}

// fit returns the position and the size of the largest 4:3 picture in the middle of a
// window.
func fit(width, height int) (x, y, w, h int) {
	w, h = min(width, height*4/3), min(height, width*3/4)
	return (width - w) / 2, (height - h) / 2, w, h
}
