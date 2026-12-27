package sound

import (
	"testing"

	rt "github.com/andrewloable/go-basic/runtime"
)

// Tests are headless: the package is registered, but it opens no audio device.
func TestHeadlessIsMute(t *testing.T) {
	rt.SoundBackend(440, 0.01)
	if audioCtx != nil || lastPlayer != nil {
		t.Error("the audio device was opened")
	}
}
