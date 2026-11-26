package history

import (
	"strings"

	"github.com/maxence-charriere/go-app/v11/pkg/app"

	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// watchWidth switches the Journal from a right pane to a lower pane at the
// same phone breakpoint the Project editor uses.
func (h *History) watchWidth() {
	if h.onResize != nil {
		return
	}
	h.compact = uiutil.CompactScreen()
	h.onResize = app.FuncOf(func(app.Value, []app.Value) any {
		if !h.mounted {
			return nil
		}
		h.compoCtx.Dispatch(func(ctx app.Context) {
			h.compact = uiutil.CompactScreen()
			ctx.Update()
		})
		return nil
	})
	app.Window().Call("addEventListener", "resize", h.onResize)
}

func (h *History) noResize() {
	if h.onResize == nil {
		return
	}
	app.Window().Call("removeEventListener", "resize", h.onResize)
	h.onResize.Release()
	h.onResize = nil
}

// listenKeys gives the shown History mode the playback keyboard: arrows step
// by entry, Space plays or pauses, End jumps to now and Home to the first
// entry. Fields and native controls keep their own keyboard.
func (h *History) listenKeys() {
	if h.onKeyDown != nil {
		return
	}
	h.onKeyDown = app.FuncOf(func(_ app.Value, args []app.Value) any {
		if len(args) == 0 || !h.Shown {
			return nil
		}
		h.handleKey(args[0])
		return nil
	})
	app.Window().Call("addEventListener", "keydown", h.onKeyDown)
}

func (h *History) noKeys() {
	if h.onKeyDown == nil {
		return
	}
	app.Window().Call("removeEventListener", "keydown", h.onKeyDown)
	h.onKeyDown.Release()
	h.onKeyDown = nil
}

func (h *History) handleKey(event app.Value) {
	if uiutil.KeyEventTyping(event) {
		return
	}
	tagName := strings.ToUpper(event.Get("target").Get("tagName").String())
	key := event.Get("key").String()
	if historyKeyIgnored(tagName, key) {
		return
	}
	switch key {
	case "ArrowLeft":
		event.Call("preventDefault")
		h.compoCtx.Dispatch(func(app.Context) { h.step(-1) })
	case "ArrowRight":
		event.Call("preventDefault")
		h.compoCtx.Dispatch(func(app.Context) { h.step(1) })
	case " ":
		event.Call("preventDefault")
		h.compoCtx.Dispatch(func(app.Context) { h.togglePlayback() })
	case "Home":
		event.Call("preventDefault")
		h.compoCtx.Dispatch(func(app.Context) { h.home() })
	case "End":
		event.Call("preventDefault")
		h.compoCtx.Dispatch(func(app.Context) { h.openCurrent() })
	}
}

// historyKeyIgnored reports whether a keydown on tagName belongs to a native
// control: a select keeps its arrows and a button keeps Space. A button owns
// nothing else, so the arrows still step after a click on one (a Journal row,
// Play), which the mode's single key listener would otherwise lose.
func historyKeyIgnored(tagName, key string) bool {
	switch tagName {
	case "SELECT":
		return true
	case "BUTTON":
		return key == " "
	}
	return false
}
