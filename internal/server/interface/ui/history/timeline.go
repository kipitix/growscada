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

// renderTimeline is the hybrid scale: its geometry is wall-clock time, while
// every position it can stop at is a Journal entry. Dragging snaps to the
// greatest entry at or before the selected moment.
func (h *History) renderTimeline() app.UI {
	start, end := h.timelineDomain()
	value := h.scrub
	if value < 0 {
		value = h.timelineRatio(h.positionTime(h.cursor), start, end)
	}
	tickCount := 5
	if h.compact {
		tickCount = 3
	}
	ticks := make([]app.UI, tickCount)
	for i := range ticks {
		ratio := float64(i) / float64(len(ticks)-1)
		at := start.Add(time.Duration(ratio * float64(end.Sub(start))))
		ticks[i] = app.Div().
			Style("position", "absolute").
			Style("left", fmt.Sprintf("%.2f%%", float64(ratio)*100)).
			Style("transform", "translateX(-50%)").
			Style("font-size", "10px").
			Style("font-variant-numeric", "tabular-nums").
			Style("color", "var(--text-3)").
			Style("white-space", "nowrap").
			Text(formatTick(at))
	}
	markers := make([]app.UI, 0)
	for _, entry := range h.visibleEntries(start, end) {
		if entry.Type != recordv0.EntryTypeDeployment || entry.Deployment == nil {
			continue
		}
		entry := entry
		ratio := h.timelineRatio(entryTime(entry), start, end)
		markers = append(markers, uiutil.IconButton(app.Text("◆"), "accent", true,
			deploymentSummary(entry), uiutil.ButtonBar,
			func(app.Context, app.Event) { h.seekTo(entry.Seq, true) }).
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
							h.scrub = parseScrub(ctx.JSSrc().Get("value").String())
							ctx.Update()
						}).
						OnChange(func(ctx app.Context, _ app.Event) { h.commitScrub(ctx) }),
					app.Div().Style("position", "absolute").Style("left", "0").Style("right", "0").
						Style("bottom", "0").Body(ticks...),
				),
		)
}

func (h *History) commitScrub(ctx app.Context) {
	value := h.scrub
	h.scrub = -1
	if value < 0 || len(h.entries) == 0 {
		ctx.Update()
		return
	}
	start, end := h.timelineDomain()
	at := scrubMoment(start, end, value)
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

// scrubMoment maps a 0..timelineSteps scrubber value onto the scale. The span
// is scaled in floating point: a history of a few months overflows a
// time.Duration when multiplied by the steps in integers, and the right part
// of the scale then lands on a wrapped, wrong moment.
func scrubMoment(start, end time.Time, value int) time.Time {
	if !end.After(start) || value <= 0 {
		return start
	}
	if value >= timelineSteps {
		return end
	}
	return start.Add(time.Duration(float64(end.Sub(start)) * float64(value) / float64(timelineSteps)))
}

func (h *History) timelineDomain() (time.Time, time.Time) {
	if len(h.entries) == 0 {
		return time.Time{}, time.Time{}
	}
	first := entryTime(h.entries[0])
	last := h.positionTime(h.live)
	if last.Before(first) {
		last = first
	}
	if h.zoom <= 0 || !last.After(first) {
		return first, last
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
	return start, start.Add(h.zoom)
}

func (h *History) timelineRatio(at, start, end time.Time) int {
	if !end.After(start) {
		return 0
	}
	if !at.After(start) {
		return 0
	}
	if !at.Before(end) {
		return timelineSteps
	}
	return int(float64(at.Sub(start)) / float64(end.Sub(start)) * timelineSteps)
}

func timelinePercent(step int) float64 {
	return float64(step) / timelineSteps * 100
}

func (h *History) visibleEntries(start, end time.Time) []recordv0.Entry {
	visible := make([]recordv0.Entry, 0, len(h.entries))
	for _, entry := range h.entries {
		at := entryTime(entry)
		if at.Before(start) {
			continue
		}
		if at.After(end) {
			break
		}
		visible = append(visible, entry)
	}
	return visible
}

func (h *History) renderZoomControls() app.UI {
	span := h.loadedSpan()
	current := h.zoom
	if current <= 0 {
		current = span
	}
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
			uiutil.Button("All", "", len(h.entries) > 0 && !h.allLoaded && !h.loadingAll && !h.loadingEarlier,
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

func (h *History) zoomIn() {
	current := h.zoom
	if current <= 0 {
		current = h.loadedSpan()
	}
	next := current / 2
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
		h.updateTimeline()
		return
	}
	if h.loadingAll {
		return
	}
	h.loadingAll = true
	h.loadAllEarlier(func() {
		h.loadingAll = false
		h.updateTimeline()
	})
	h.updateTimeline()
}

func (h *History) loadAllEarlier(done func()) {
	if len(h.entries) == 0 || h.allLoaded || h.loadErr != "" {
		done()
		return
	}
	h.loadEarlier(func() { h.loadAllEarlier(done) })
}

func (h *History) updateTimeline() {
	if h.mounted {
		h.compoCtx.Update()
	}
}

func (h *History) setZoom(zoom time.Duration) {
	if zoom < minZoom {
		zoom = 0 // the whole loaded window
	}
	h.stopPlayback()
	h.zoom = zoom
	if zoom > 0 {
		start, _ := h.timelineDomain()
		h.ensureStartLoaded(start, func() {
			if h.mounted {
				h.compoCtx.Update()
			}
		})
	}
	if h.mounted {
		h.compoCtx.Update()
	}
}

// ensureStartLoaded pages backwards until the scale's left edge is loaded or
// the Project's first entry is reached. The Journal has no "before" query, so a
// sparse global sequence may take more than one window to find older entries.
func (h *History) ensureStartLoaded(start time.Time, done func()) {
	if len(h.entries) == 0 || h.entries[0].Seq <= 0 || !entryTime(h.entries[0]).After(start) {
		done()
		return
	}
	h.loadEarlier(func() { h.ensureStartLoaded(start, done) })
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
	h.loadEarlierPage(max64(0, h.entries[0].Seq-journalPageSize), done)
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
		if len(older) == 0 && from > 0 {
			h.loadEarlierPage(max64(0, from-journalPageSize), done)
			return
		}
		if from == 0 {
			h.allLoaded = true
		}
		h.loadingEarlier = false
		done()
		ctx.Update()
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
