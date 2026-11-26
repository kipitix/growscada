package uiutil

import "github.com/maxence-charriere/go-app/v11/pkg/app"

// CompactScreen reports whether the screen is a phone's, at the breakpoint the
// styles use (max-width: 720px). A build without a browser is a desktop screen.
func CompactScreen() bool {
	window := app.Window()
	if !window.Truthy() {
		return false
	}
	media := window.Call("matchMedia", "(max-width: 720px)")
	return media.Truthy() && media.Get("matches").Bool()
}
