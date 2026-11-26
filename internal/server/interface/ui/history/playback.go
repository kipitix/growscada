package history

import (
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/maxence-charriere/go-app/v11/pkg/app"

	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

type playbackMode string

const (
	playbackTime    playbackMode = "time"
	playbackEntries playbackMode = "entries"

	timeTick    = 100 * time.Millisecond
	entriesTick = 500 * time.Millisecond
)

func (m playbackMode) valid() bool { return m == playbackTime || m == playbackEntries }

func (h *History) canPlay() bool {
	return h.player != nil && h.loaded && h.cursor < h.live
}

func (h *History) togglePlayback() {
	if h.playing {
		h.stopPlayback()
		return
	}
	if !h.canPlay() {
		return
	}
	h.playing = true
	h.playAnchor = h.positionTime(h.cursor)
	h.playLast = h.now()
	h.schedulePlayback()
	if h.mounted {
		h.compoCtx.Update()
	}
}

func (h *History) stopPlayback() {
	h.playToken++
	h.playing, h.playScheduled = false, false
}

func (h *History) schedulePlayback() {
	if !h.playing || h.playScheduled {
		return
	}
	h.playScheduled = true
	token := h.playToken
	delay := timeTick
	if h.playback == playbackEntries {
		delay = entriesTick
	}
	h.after(delay, func() {
		if token != h.playToken || !h.playing {
			return
		}
		h.playScheduled = false
		h.playbackTick()
	})
}

// playbackTick advances by wall-clock time or by one entry. Time playback keeps
// a continuous target between ticks, so snapping to a sparse entry does not
// make it lose the elapsed time.
func (h *History) playbackTick() {
	if !h.playing || h.player == nil {
		return
	}
	if h.playback == playbackEntries {
		next := int64(0)
		index := sort.Search(len(h.entries), func(i int) bool { return h.entries[i].Seq > h.cursor })
		if index < len(h.entries) {
			next = h.entries[index].Seq
		}
		if next == 0 {
			h.stopPlayback()
			return
		}
		h.seekTo(next, false)
	} else {
		now := h.now()
		target := h.playAnchor.Add(now.Sub(h.playLast) * time.Duration(h.speed))
		// The target is the anchor of the next tick: keeping the starting one
		// would measure every tick from the same moment and lose the elapsed
		// time, freezing the cursor after the first tick.
		h.playAnchor, h.playLast = target, now
		if position := h.entryAtOrBefore(target); position > h.cursor {
			h.seekTo(position, false)
		}
		if !target.Before(h.positionTime(h.live)) || h.cursor >= h.live {
			h.stopPlayback()
			return
		}
	}
	if h.playing {
		h.schedulePlayback()
	}
}

func (h *History) setPlayback(ctx app.Context, mode playbackMode) {
	if !mode.valid() || mode == h.playback {
		return
	}
	h.stopPlayback()
	h.playback = mode
	ctx.LocalStorage().Set(playbackKey, string(mode))
	ctx.Update()
}

func (h *History) setSpeed(ctx app.Context, speed int) {
	if speed != 1 && speed != 10 && speed != 60 && speed != 600 {
		return
	}
	if h.playing && h.playback == playbackTime {
		h.playAnchor = h.positionTime(h.cursor)
		h.playLast = h.now()
	}
	h.speed = speed
	ctx.Update()
}

// positionTime maps a Journal position onto the scale. Positions are global
// and may have gaps; between two entries the time is interpolated by position.
func (h *History) positionTime(position int64) time.Time {
	if len(h.entries) == 0 {
		return time.Time{}
	}
	index := sort.Search(len(h.entries), func(i int) bool { return h.entries[i].Seq >= position })
	if index < len(h.entries) && h.entries[index].Seq == position {
		return entryTime(h.entries[index])
	}
	if index == 0 {
		return entryTime(h.entries[0])
	}
	if index == len(h.entries) {
		return entryTime(h.entries[len(h.entries)-1])
	}
	before, after := h.entries[index-1], h.entries[index]
	start, end := entryTime(before), entryTime(after)
	if !end.After(start) || after.Seq <= before.Seq {
		return start
	}
	// The share is scaled in floating point: a long gap between two entries
	// overflows a time.Duration in the integer product.
	share := float64(position-before.Seq) / float64(after.Seq-before.Seq)
	return start.Add(time.Duration(float64(end.Sub(start)) * share))
}

// entryAtOrBefore snaps a wall-clock moment to the greatest loaded position at
// or before it. Zero means the moment precedes the loaded window.
func (h *History) entryAtOrBefore(at time.Time) int64 {
	position := int64(0)
	for _, entry := range h.entries {
		if entryTime(entry).After(at) {
			break
		}
		position = entry.Seq
	}
	return position
}

func (h *History) renderControls() app.UI {
	playText := "Play"
	playKind := "accent"
	if h.playing {
		playText, playKind = "Pause", ""
	}
	speedOptions := make([]app.UI, 0, 4)
	for _, speed := range []int{1, 10, 60, 600} {
		speedOptions = append(speedOptions, app.Option().Value(strconv.Itoa(speed)).
			Selected(h.playback == playbackTime && h.speed == speed).Text(fmt.Sprintf("×%d", speed)))
	}
	if h.playback == playbackEntries {
		speedOptions = []app.UI{app.Option().Value("2").Selected(true).Text("2 entries/s")}
	}
	return app.Div().
		Attr("data-history-controls", "true").
		Style("display", "flex").
		Style("flex-wrap", "wrap").
		Style("align-items", "center").
		Style("gap", "6px").
		Style("padding", "6px 10px").
		Style("border-bottom", "1px solid var(--border)").
		Style("background", "var(--bg-elevated)").
		Body(
			uiutil.Button("←", "", h.hasPrevious(), "Previous Journal entry", uiutil.ButtonBar,
				func(app.Context, app.Event) { h.step(-1) }),
			uiutil.Button(playText, playKind, h.canPlay() || h.playing, playTitle(h.playing), uiutil.ButtonBar,
				func(app.Context, app.Event) { h.togglePlayback() }),
			uiutil.Button("→", "", h.hasNext(), "Next Journal entry", uiutil.ButtonBar,
				func(app.Context, app.Event) { h.step(1) }),
			uiutil.Button("Home", "", len(h.entries) > 0, "First Journal entry", uiutil.ButtonBar,
				func(app.Context, app.Event) { h.home() }),
			uiutil.Button("Now", "accent", h.live > 0 && h.cursor != h.live, "Jump to the live edge", uiutil.ButtonBar,
				func(app.Context, app.Event) { h.openCurrent() }),
			app.Select().
				Attr("data-history-playback", "true").
				Style("min-height", "30px").
				Style("font-size", "12px").
				Style("background", "var(--input-bg)").
				Style("color", "var(--text)").
				Body(
					app.Option().Value(string(playbackTime)).Selected(h.playback == playbackTime).Text("Time"),
					app.Option().Value(string(playbackEntries)).Selected(h.playback == playbackEntries).Text("Entries"),
				).
				OnChange(func(ctx app.Context, _ app.Event) {
					h.setPlayback(ctx, playbackMode(ctx.JSSrc().Get("value").String()))
				}),
			app.Select().
				Attr("data-history-speed", "true").
				Style("min-height", "30px").
				Style("font-size", "12px").
				Style("background", "var(--input-bg)").
				Style("color", "var(--text)").
				Disabled(h.playback == playbackEntries).
				Body(speedOptions...).
				OnChange(func(ctx app.Context, _ app.Event) {
					speed, _ := strconv.Atoi(ctx.JSSrc().Get("value").String())
					h.setSpeed(ctx, speed)
				}),
			app.Span().
				Attr("data-history-position", "true").
				Style("font-size", "12px").
				Style("font-variant-numeric", "tabular-nums").
				Style("color", "var(--text-2)").
				Text(fmt.Sprintf("#%d · %s", h.cursor, formatHistoryTime(h.positionTime(h.cursor)))),
			app.Div().Style("flex", "1"),
			h.renderZoomControls(),
		)
}

func playTitle(playing bool) string {
	if playing {
		return "Pause playback"
	}
	return "Play History"
}

func (h *History) hasPrevious() bool {
	index := sort.Search(len(h.entries), func(i int) bool { return h.entries[i].Seq >= h.cursor })
	if index > 0 {
		return true
	}
	// The window loaded so far may not start at the Project's first entry: the
	// arrow loads the page before it.
	return !h.allLoaded && len(h.entries) > 0 && h.entries[0].Seq > 0
}

func (h *History) hasNext() bool {
	index := sort.Search(len(h.entries), func(i int) bool { return h.entries[i].Seq > h.cursor })
	return index < len(h.entries)
}

func formatHistoryTime(at time.Time) string {
	if at.IsZero() {
		return "—"
	}
	return at.Format("Jan 02 15:04:05")
}
