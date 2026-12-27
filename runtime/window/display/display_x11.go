//go:build (linux && !android) || freebsd || netbsd || openbsd

package display

import "os"

// Ebitengine connects to the X server in an init function. This one runs earlier:
// Go initializes the packages that are ready in the order of their import paths.
// This package is ready before net, which Ebitengine needs on these systems, or
// together with it, and its path comes before "net". So it must import only os.
func init() {
	if os.Getenv("DISPLAY") == "" {
		os.Stderr.WriteString("This program uses graphics and needs a display, but the variable DISPLAY is not set. Without a screen, start it with xvfb-run.\n")
		os.Exit(1)
	}
}
