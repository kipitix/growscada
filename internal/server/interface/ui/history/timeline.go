package history

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/maxence-charriere/go-app/v11/pkg/app"

	recordv0 "github.com/kipitix/growscada/contract/record/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

const (
	timelineSteps = 1000
	minZoom       = time.Minute
)

// scaleSpan is the wall-clock stretch the scale shows, from its first moment to
// its last.
type scaleSpan struct {
	start, end time.Time
}

// atRatio maps a 0..1 share of the span onto a moment. The share is scaled in
// floating point: a history of a few months overflows a time.Duration when
// multiplied by the steps in integers, and the right part of the scale then
// lands on a wrapped, wrong moment.
func (s scaleSpan) atRatio(ratio float64) time.Time {
	if !s.end.After(s.start) || ratio <= 0 {
		return s.start
	}
	if ratio >= 1 {
		return s.end
	}
	return s.start.Add(time.Duration(float64(s.end.Sub(s.start)) * ratio))
}

// moment maps a 0..timelineSteps scrubber value onto the span.
func (s scaleSpan) moment(value int) time.Time {
	return s.atRatio(float64(value) / float64(timelineSteps))
}

// ratio maps a moment onto the 0..timelineSteps scrubber value it sits at.
func (s scaleSpan) ratio(at time.Time) int {
	if !s.end.After(s.start) || !at.After(s.start) {
		return 0
	}
	if !at.Before(s.end) {
		return timelineSteps
	}
	return int(float64(at.Sub(s.start)) / float64(s.end.Sub(s.start)) * timelineSteps)
}

// timelinePercent is a scrubber value's place on the scale, in per cent.
func timelinePercent(step int) float64 {
	return float64(step) / timelineSteps * 100
}

// renderTimeline is the hybrid scale: its geometry is wall-clock time, while
// every position it can stop at is a Journal entry. Dragging snaps to the
// greatest entry at or before the selected moment.
func (h *History) renderTimeline() app.UI {
	domain := h.timelineDomain()
	value := h.scrubValue
	if !h.scrubbing {
		value = domain.ratio(h.positionTime(h.cursor))
	}
	tickCount := 5
	if h.compact {
		tickCount = 3
	}
	ticks := make([]app.UI, tickCount)
	for i := range ticks {
		ratio := float64(i) / float64(len(ticks)-1)
		tick := app.Div().
			Style("position", "absolute").
			Style("font-size", "10px").
			Style("font-variant-numeric", "tabular-nums").
			Style("color", "var(--text-3)").
			Style("white-space", "nowrap").
			Style("line-height", "1").
			Text(formatTick(domain.atRatio(ratio)))
		// The first and the last label sit flush with the scale: a label centred
		// on its moment would stick out of the pane at either end.
		switch i {
		case 0:
			tick = tick.Style("left", "0")
		case len(ticks) - 1:
			tick = tick.Style("right", "0")
		default:
			tick = tick.Style("left", fmt.Sprintf("%.2f%%", ratio*100)).
				Style("transform", "translateX(-50%)")
		}
		ticks[i] = tick
	}
	markers := make([]app.UI, 0)
	for _, entry := range h.visibleEntries(domain) {
		if entry.Type != recordv0.EntryTypeDeployment || entry.Deployment == nil {
			continue
		}
		entry := entry
		ratio := domain.ratio(entryTime(entry))
		markers = append(markers, uiutil.IconButton(app.Text("◆"), "accent", true,
			uiutil.RecordDeploymentText(entry.Deployment), uiutil.ButtonBar,
			func(app.Context, app.Event) { h.seekTo(entry.Seq, true) },
			app.EventScope(strconv.FormatInt(entry.Seq, 10))).
			Attr("data-history-deployment-marker", fmt.Sprint(entry.Deployment.Number)).
			Style("position", "absolute").
			Style("left", fmt.Sprintf("%.2f%%", timelinePercent(ratio))).
			Style("top", "0").
			Style("transform", "translateX(-50%)"))
	}
	return app.Div().
		Attr("data-history-timeline", "true").
		Style("flex-shrink", "0").
		Style("padding", "8px 12px 6px").
		Style("border-top", "1px solid var(--border)").
		Style("background", "var(--bg-elevated)").
		OnWheel(func(_ app.Context, event app.Event) {
			delta := event.Get("deltaY").Float()
			if delta == 0 {
				return
			}
			event.PreventDefault()
			h.zoomWheel(delta)
		}).
		Body(
			app.Div().
				Style("position", "relative").
				Style("height", "46px").
				Style("margin", "0 4px").
				Body(
					app.Div().Style("position", "absolute").Style("left", "0").Style("right", "0").
						Style("top", "20px").Style("height", "2px").Style("background", "var(--border)"),
					app.Div().Style("position", "absolute").Style("inset", "0").Body(markers...),
					app.Input().
						Attr("data-history-scrubber", "true").
						Attr("id", "gs-history-scrubber").
						Attr("name", "history-scrubber").
						Attr("aria-label", "History time").
						Type("range").
						Min("0").
						Max(fmt.Sprint(timelineSteps)).
						Value(fmt.Sprint(value)).
						Disabled(len(h.entries) == 0).
						Style("position", "absolute").
						Style("left", "0").
						Style("right", "0").
						Style("top", "12px").
						Style("width", "100%").
						Style("margin", "0").
						Style("accent-color", "var(--accent)").
						OnInput(func(ctx app.Context, _ app.Event) {
							h.scrubbing, h.scrubValue = true, parseScrub(ctx.JSSrc().Get("value").String())
							h.update()
						}).
						OnChange(func(ctx app.Context, _ app.Event) { h.commitScrub(ctx) }),
					// The labels sit in a row of their own at the foot of the
					// scale: a zero-height row would let them spill out of the
					// pane and over what stands below it.
					app.Div().Style("position", "absolute").Style("left", "0").Style("right", "0").
						Style("bottom", "0").Style("height", "12px").Body(ticks...),
				),
		)
}

func (h *History) commitScrub(ctx app.Context) {
	if !h.scrubbing || len(h.entries) == 0 {
		h.scrubbing = false
		h.update()
		return
	}
	value := h.scrubValue
	h.scrubbing = false
	at := h.timelineDomain().moment(value)
	position := h.entryAtOrBefore(at)
	if position == 0 && at.Before(entryTime(h.entries[0])) {
		h.loadEarlier(func() {
			if position := h.entryAtOrBefore(at); position > 0 {
				h.seekTo(position, true)
			}
		})
		return
	}
	h.seekTo(position, true)
}

func (h *History) timelineDomain() scaleSpan {
	if len(h.entries) == 0 {
		return scaleSpan{}
	}
	first := entryTime(h.entries[0])
	last := h.positionTime(h.live)
	if last.Before(first) {
		last = first
	}
	if h.zoom <= 0 || !last.After(first) {
		return scaleSpan{start: first, end: last}
	}
	start := h.positionTime(h.cursor).Add(-h.zoom / 2)
	if start.Before(first) {
		start = first
	}
	if start.Add(h.zoom).After(last) {
		start = last.Add(-h.zoom)
	}
	if start.Before(first) {
		start = first
	}
	return scaleSpan{start: start, end: start.Add(h.zoom)}
}

func (h *History) visibleEntries(s scaleSpan) []recordv0.Entry {
	visible := make([]recordv0.Entry, 0, len(h.entries))
	for _, entry := range h.entries {
		at := entryTime(entry)
		if at.Before(s.start) {
			continue
		}
		if at.After(s.end) {
			break
		}
		visible = append(visible, entry)
	}
	return visible
}

func (h *History) renderZoomControls() app.UI {
	current := h.zoomSpan()
	return app.Div().
		Style("display", "flex").
		Style("align-items", "center").
		Style("gap", "4px").
		Body(
			uiutil.Button("−", "", h.zoom > 0, "Zoom out", uiutil.ButtonBar,
				func(app.Context, app.Event) { h.zoomOut() }),
			app.Span().
				Attr("data-history-zoom", "true").
				Style("min-width", "84px").
				Style("text-align", "center").
				Style("font-size", "11px").
				Style("color", "var(--text-3)").
				Text(h.zoomLabel()),
			uiutil.Button("+", "", current > minZoom, "Zoom in", uiutil.ButtonBar,
				func(app.Context, app.Event) { h.zoomIn() }),
			uiutil.IconButton(uiutil.IconFitAll(), "", len(h.entries) > 0 && !h.allLoaded && !h.loadingAll && !h.loadingEarlier,
				"Show the whole History", uiutil.ButtonBar,
				func(app.Context, app.Event) { h.zoomAll() }),
		)
}

func (h *History) loadedSpan() time.Duration {
	if len(h.entries) == 0 {
		return 0
	}
	span := h.positionTime(h.live).Sub(entryTime(h.entries[0]))
	if span < 0 {
		return 0
	}
	return span
}

func (h *History) zoomLabel() string {
	if h.zoom <= 0 {
		if h.allLoaded {
			return "All history"
		}
		return "Loaded window"
	}
	return formatZoom(h.zoom)
}

// zoomSpan is the zoom in effect: a zero zoom means the whole loaded window,
// so a control or a step that needs a duration reads it here instead of
// re-deriving the fallback from the loaded entries.
func (h *History) zoomSpan() time.Duration {
	if h.zoom > 0 {
		return h.zoom
	}
	return h.loadedSpan()
}

func (h *History) zoomIn() {
	next := h.zoomSpan() / 2
	if next < minZoom {
		next = minZoom
	}
	h.setZoom(next)
}

func (h *History) zoomOut() {
	current := h.zoom
	if current <= 0 {
		h.setZoom(0)
		return
	}
	next := current * 2
	if span := h.loadedSpan(); span <= next {
		h.setZoom(0)
		return
	}
	h.setZoom(next)
}

func (h *History) zoomWheel(delta float64) {
	switch {
	case delta < 0:
		h.zoomIn()
	case delta > 0:
		h.zoomOut()
	}
}

// zoomAll shows the Project's whole retained history, paging backwards until
// the first entry is loaded rather than stopping at the initial window.
func (h *History) zoomAll() {
	h.stopPlayback()
	h.zoom = 0
	h.loadErr = ""
	if len(h.entries) == 0 || h.allLoaded {
		h.update()
		return
	}
	if h.loadingAll {
		return
	}
	if h.loadingEarlier {
		return
	}
	h.loadingAll = true
	h.loadAllEarlier(func() {
		h.loadingAll = false
		h.update()
	})
	h.update()
}

func (h *History) loadAllEarlier(done func()) {
	// A page already in flight owns the continuation: its own callback returns
	// here once the page is in. Calling loadEarlier now would get its done
	// synchronously and re-enter this function with nothing changed.
	if len(h.entries) == 0 || h.allLoaded || h.loadErr != "" || h.loadingEarlier || h.entries[0].Seq <= 0 {
		done()
		return
	}
	h.loadEarlier(func() { h.loadAllEarlier(done) })
}

func (h *History) setZoom(zoom time.Duration) {
	if zoom < minZoom {
		zoom = 0 // the whole loaded window
	}
	h.stopPlayback()
	h.zoom = zoom
	// The scale's left edge never goes before the loaded window: timelineDomain
	// clamps it to the first loaded entry, so no page has to be read for a zoom.
	h.update()
}

func (h *History) loadEarlier(done func()) {
	if len(h.entries) == 0 || h.entries[0].Seq <= 0 {
		done()
		return
	}
	if h.loadingEarlier {
		done()
		return
	}
	h.loadingEarlier = true
	h.loadEarlierPage(max(0, h.entries[0].Seq-journalPageSize), done)
}

func (h *History) loadEarlierPage(from int64, done func()) {
	gen := h.generation
	uiutil.Call(h.compoCtx, func(c context.Context) ([]recordv0.Entry, error) {
		return h.content.Journal(c, from, journalPageSize)
	}, func(ctx app.Context, entries []recordv0.Entry) {
		if gen != h.generation {
			return
		}
		oldest := h.entries[0].Seq
		h.loadErr = ""
		older := make([]recordv0.Entry, 0, len(entries))
		for _, entry := range entries {
			if entry.Seq < oldest {
				older = append(older, entry)
			}
		}
		h.mergeEntries(older)
		h.loaded = true
		if len(older) == 0 && from > 0 {
			h.loadEarlierPage(max(0, from-journalPageSize), done)
			return
		}
		if from == 0 {
			h.allLoaded = true
		}
		h.loadingEarlier = false
		done()
		h.update()
	}, func(ctx app.Context, err error) {
		if gen != h.generation {
			return
		}
		h.loadingEarlier = false
		h.readFailed(ctx, err)
		done()
	})
}

// parseScrub reads the range input's string value without assuming the DOM
// coercion syscall/js.Int performs on numbers.
func parseScrub(text string) int {
	value, err := strconv.Atoi(text)
	if err != nil || value < 0 {
		return 0
	}
	if value > timelineSteps {
		return timelineSteps
	}
	return value
}

func formatTick(at time.Time) string {
	if at.IsZero() {
		return "—"
	}
	if at.Hour() == 0 && at.Minute() == 0 && at.Second() == 0 {
		return at.Format("Jan 02")
	}
	return at.Format("15:04:05")
}

func formatZoom(duration time.Duration) string {
	switch {
	case duration >= 24*time.Hour:
		return fmt.Sprintf("%.0fd", duration.Hours()/24)
	case duration >= time.Hour:
		return fmt.Sprintf("%.0fh", duration.Hours())
	case duration >= time.Minute:
		return fmt.Sprintf("%.0fm", duration.Minutes())
	default:
		return fmt.Sprintf("%.0fs", duration.Seconds())
	}
}
