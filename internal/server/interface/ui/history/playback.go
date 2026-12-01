package history

import (
	"fmt"
	"strconv"
	"time"

	"github.com/maxence-charriere/go-app/v11/pkg/app"

	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

type playMode string

const (
	playTime    playMode = "time"
	playEntries playMode = "entries"

	timeTick    = 100 * time.Millisecond
	entriesTick = 500 * time.Millisecond
)

// playSpeeds are the wall-clock multipliers of the playing controls, in the
// order the selector shows them.
var playSpeeds = []int{1, 10, 60, 600}

func (m playMode) valid() bool { return m == playTime || m == playEntries }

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
	h.update()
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
	if h.playMode == playEntries {
		delay = entriesTick
	}
	h.after(delay, func() {
		if token != h.playToken || !h.playing {
			return
		}
		h.playScheduled = false
		h.playTick()
	})
}

// playTick advances by wall-clock time or by one entry. Playing by time keeps
// a continuous target between ticks, so snapping to a sparse entry does not
// make it lose the elapsed time.
func (h *History) playTick() {
	if !h.playing || h.player == nil {
		return
	}
	if h.playMode == playEntries {
		next := int64(0)
		index := indexAfter(h.entries, h.cursor)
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

func (h *History) setPlayMode(ctx app.Context, mode playMode) {
	if !mode.valid() || mode == h.playMode {
		return
	}
	h.stopPlayback()
	h.playMode = mode
	ctx.LocalStorage().Set(playModeKey, string(mode))
	h.update()
}

func (h *History) setSpeed(ctx app.Context, speed int) {
	valid := false
	for _, candidate := range playSpeeds {
		if speed == candidate {
			valid = true
			break
		}
	}
	if !valid {
		return
	}
	if h.playing && h.playMode == playTime {
		h.playAnchor = h.positionTime(h.cursor)
		h.playLast = h.now()
	}
	h.speed = speed
	h.update()
}

// positionTime maps a Journal position onto the scale. Positions are global
// and may have gaps; between two entries the time is interpolated by position.
func (h *History) positionTime(position int64) time.Time {
	if len(h.entries) == 0 {
		return time.Time{}
	}
	index := indexAtOrAfter(h.entries, position)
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

// historySelect styles a native select of the controls row: the app's one
// button metric for its closed face, the theme stating its colours.
func historySelect() app.HTMLSelect {
	return app.Select().
		Style("min-height", "30px").
		Style("font-size", "12px").
		Style("background", "var(--input-bg)").
		Style("color", "var(--text)")
}

func (h *History) renderControls() app.UI {
	playIcon := uiutil.IconPlay()
	playKind := "accent"
	if h.playing {
		playIcon, playKind = uiutil.IconPause(), ""
	}
	speedOptions := make([]app.UI, 0, len(playSpeeds))
	for _, speed := range playSpeeds {
		speedOptions = append(speedOptions, app.Option().Value(strconv.Itoa(speed)).
			Selected(h.playMode == playTime && h.speed == speed).Text(fmt.Sprintf("×%d", speed)))
	}
	if h.playMode == playEntries {
		perSecond := int(time.Second / entriesTick)
		speedOptions = []app.UI{app.Option().Value(strconv.Itoa(perSecond)).Selected(true).
			Text(fmt.Sprintf("%d entries/s", perSecond))}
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
			uiutil.IconButton(playIcon, playKind, h.canPlay() || h.playing, playTitle(h.playing), uiutil.ButtonBar,
				func(app.Context, app.Event) { h.togglePlayback() }),
			uiutil.Button("→", "", h.hasNext(), "Next Journal entry", uiutil.ButtonBar,
				func(app.Context, app.Event) { h.step(1) }),
			uiutil.IconButton(uiutil.IconHome(), "", len(h.entries) > 0, "First Journal entry", uiutil.ButtonBar,
				func(app.Context, app.Event) { h.home() }),
			uiutil.IconButton(uiutil.IconLive(), "accent", h.live > 0 && h.cursor != h.live, "Jump to the live edge", uiutil.ButtonBar,
				func(app.Context, app.Event) { h.openCurrent() }),
			historySelect().
				Attr("data-history-play-mode", "true").
				Attr("id", "gs-history-play-mode").
				Attr("name", "history-play-mode").
				Attr("aria-label", "Playback mode").
				Body(
					app.Option().Value(string(playTime)).Selected(h.playMode == playTime).Text("Time"),
					app.Option().Value(string(playEntries)).Selected(h.playMode == playEntries).Text("Entries"),
				).
				OnChange(func(ctx app.Context, _ app.Event) {
					h.setPlayMode(ctx, playMode(ctx.JSSrc().Get("value").String()))
				}),
			historySelect().
				Attr("data-history-speed", "true").
				Attr("id", "gs-history-speed").
				Attr("name", "history-speed").
				Attr("aria-label", "Playback speed").
				Disabled(h.playMode == playEntries).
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
		return "Pause History"
	}
	return "Play History"
}

func (h *History) hasPrevious() bool {
	index := indexAtOrAfter(h.entries, h.cursor)
	if index > 0 {
		return true
	}
	// The window loaded so far may not start at the Project's first entry: the
	// arrow loads the page before it.
	return !h.allLoaded && len(h.entries) > 0 && h.entries[0].Seq > 0
}

func (h *History) hasNext() bool {
	index := indexAfter(h.entries, h.cursor)
	return index < len(h.entries)
}

func formatHistoryTime(at time.Time) string {
	if at.IsZero() {
		return "—"
	}
	return at.Format("Jan 02 15:04:05")
}
