package window

import "github.com/hajimehoshi/ebiten/v2"

// DrawFinalScreen implements ebiten.FinalScreenDrawer. It scales the screen with
// the nearest-neighbor filter, for the look of large pixels.
func (g *graphicsWindow) DrawFinalScreen(screen ebiten.FinalScreen, offscreen *ebiten.Image, geoM ebiten.GeoM) {
	screen.DrawImage(offscreen, &ebiten.DrawImageOptions{GeoM: geoM})
}
