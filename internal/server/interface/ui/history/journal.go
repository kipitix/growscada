package history

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	recordv0 "github.com/kipitix/growscada/contract/record/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/player"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

const journalWindow = 100

// renderJournal is the right pane on a desktop and a full-width lower pane on a
// phone. Its width and collapsed state are local view state, not user settings
// on the server (ADR 0024).
func (h *History) renderJournal(view player.View) app.UI {
	if h.journalCollapsed {
		return h.renderCollapsedJournal()
	}
	panel := app.Div().
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("flex", "1").
		Style("min-height", "0").
		Style("background", "var(--surface)").
		Body(
			app.Div().
				Attr("data-history-journal-header", "true").
				Style("display", "flex").
				Style("align-items", "center").
				Style("gap", "6px").
				Style("padding", "4px 8px").
				Style("border-bottom", "1px solid var(--border)").
				Style("font-size", "12px").
				Style("font-weight", "600").
				Body(
					app.Span().Style("flex", "1").Text("Journal"),
					uiutil.Button("Hide", "", true, "Hide the Journal panel", uiutil.ButtonBar,
						func(app.Context, app.Event) { h.toggleJournal() }),
				),
			app.Div().
				Attr("data-history-journal-list", "true").
				Style("flex", "1").
				Style("min-height", "0").
				Style("overflow-y", "auto").
				Body(h.renderJournalRows(view)...),
		)
	if h.compact {
		return app.Div().
			Attr("data-history-journal", "true").
			Style("display", "flex").
			Style("flex-direction", "column").
			Style("flex-shrink", "0").
			Style("height", "40%").
			Style("min-height", "140px").
			Style("overflow", "hidden").
			Style("border-top", "1px solid var(--border)").
			Body(panel)
	}
	return app.Div().
		Attr("data-history-journal", "true").
		Style("display", "flex").
		Style("flex-shrink", "0").
		Style("width", fmt.Sprintf("%dpx", h.journalWidth)).
		Style("min-height", "0").
		Body(
			app.Div().
				Attr("data-history-journal-resize", "true").
				Style("width", "5px").
				Style("cursor", "col-resize").
				Style("background", "var(--border)").
				OnMouseDown(h.startJournalResize),
			panel,
		)
}

func (h *History) renderCollapsedJournal() app.UI {
	button := uiutil.Button("Journal", "", true, "Show the Journal panel", uiutil.ButtonBar,
		func(app.Context, app.Event) { h.toggleJournal() })
	if h.compact {
		return app.Div().
			Attr("data-history-journal", "collapsed").
			Style("flex-shrink", "0").
			Style("height", "34px").
			Style("border-top", "1px solid var(--border)").
			Style("padding", "2px 8px").
			Body(button)
	}
	return app.Div().
		Attr("data-history-journal", "collapsed").
		Style("width", "44px").
		Style("flex-shrink", "0").
		Style("border-left", "1px solid var(--border)").
		Style("padding", "4px").
		Body(button.Style("writing-mode", "vertical-rl"))
}

func (h *History) toggleJournal() {
	h.journalCollapsed = !h.journalCollapsed
	if h.mounted {
		h.compoCtx.Update()
	}
}

func (h *History) renderJournalRows(view player.View) []app.UI {
	if len(h.entries) == 0 {
		return []app.UI{app.Div().
			Style("padding", "10px").
			Style("font-size", "12px").
			Style("color", "var(--text-muted)").
			Text("No Journal entries loaded.")}
	}
	index := indexAtOrAfter(h.entries, h.cursor)
	start := index - journalWindow/2
	if start < 0 {
		start = 0
	}
	end := start + journalWindow
	if end > len(h.entries) {
		end = len(h.entries)
		start = end - journalWindow
		if start < 0 {
			start = 0
		}
	}
	rows := make([]app.UI, 0, end-start)
	for _, entry := range h.entries[start:end] {
		entry := entry
		active := entry.Seq == h.cursor
		// A row at or before the cursor has already been played: its entry is
		// applied to the picture shown. The rows past the cursor are still ahead
		// of the playhead, so they are dimmed until playback or a seek reaches
		// them.
		played := entry.Seq <= h.cursor
		kind := ""
		if active {
			kind = "accent"
		}
		content := app.Div().
			Style("display", "flex").
			Style("align-items", "center").
			Style("gap", "8px").
			Style("width", "100%").
			Body(
				app.Span().
					Style("flex-shrink", "0").
					Style("font-variant-numeric", "tabular-nums").
					Text(entryTime(entry).Format("15:04:05")),
				app.Span().
					Style("flex-shrink", "0").
					Style("color", journalColor(entry.Type)).
					Text(string(entry.Type)),
				app.Span().
					Style("flex", "1").
					Style("min-width", "0").
					Style("overflow", "hidden").
					Style("text-overflow", "ellipsis").
					Style("white-space", "nowrap").
					Text(journalSummary(entry, view)),
			)
		rows = append(rows, uiutil.ButtonWithContent(content, kind, true,
			fmt.Sprintf("Jump to Journal entry #%d", entry.Seq), uiutil.ButtonRow,
			func(app.Context, app.Event) { h.seekTo(entry.Seq, true) }).
			Attr("data-journal-seq", fmt.Sprint(entry.Seq)).
			Attr("data-journal-played", strconv.FormatBool(played)).
			Attr("id", fmt.Sprintf("gs-journal-%d", entry.Seq)).
			Attr("aria-current", strconv.FormatBool(active)).
			Style("display", "flex").
			Style("width", "100%").
			Style("opacity", journalRowOpacity(played)).
			Style("text-align", "left"))
	}
	return rows
}

// journalRowOpacity dims a Journal row the playhead has not reached yet, so the
// played and the unplayed rows of the loaded window read apart at a glance.
func journalRowOpacity(played bool) string {
	if played {
		return "1"
	}
	return "0.5"
}

func journalSummary(entry recordv0.Entry, view player.View) string {
	switch entry.Type {
	case recordv0.EntryTypeDeployment:
		return deploymentSummary(entry)
	case recordv0.EntryTypeTagState:
		if entry.TagState == nil {
			return "Tag state"
		}
		name := entry.TagState.TagID.String()
		if tag, ok := view.Tags[entry.TagState.TagID]; ok && tag.Name != "" {
			name = tag.Name
		} else {
			name = "Tag " + shortID(entry.TagState.TagID)
		}
		value := oneLine(entry.TagState.Value)
		value = truncateRunes(value, 60)
		return fmt.Sprintf("%s = %s · %s", name, value, entry.TagState.Quality)
	default:
		return string(entry.Type)
	}
}

func deploymentSummary(entry recordv0.Entry) string {
	if entry.Deployment == nil {
		return "Deployment"
	}
	d := entry.Deployment
	return deploymentText(d.Number, apiv0.DeploymentCause(d.Cause), d.RolledBackFrom, d.SavedStateNumber)
}

func journalColor(entryType recordv0.EntryType) string {
	switch entryType {
	case recordv0.EntryTypeDeployment:
		// Blue is the way forward (ADR 0027): a Deployment entry moves the
		// Project on.
		return "var(--accent)"
	case recordv0.EntryTypeTagState:
		return "var(--text-2)"
	default:
		return "var(--text-muted)"
	}
}

// truncateRunes cuts text to at most limit runes, marking the cut with an
// ellipsis. A byte slice would split a multi-byte rune and put U+FFFD in the
// row.
func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit || limit < 1 {
		return text
	}
	return string(runes[:limit-1]) + "…"
}

func shortID(id uuid.UUID) string {
	text := id.String()
	if len(text) <= 8 {
		return text
	}
	return text[:8]
}

func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// OnUpdate keeps the selected Journal row in view as playback moves. The window
// is rendered around the cursor, so only that row needs scrolling into place.
func (h *History) OnUpdate(ctx app.Context) {
	if h.journalCollapsed || h.autoScrollSeq == 0 {
		return
	}
	seq := h.autoScrollSeq
	h.autoScrollSeq = 0
	ctx.After(0, func(app.Context) {
		row := app.Window().Get("document").Call("getElementById", fmt.Sprintf("gs-journal-%d", seq))
		if row.Truthy() {
			row.Call("scrollIntoView", map[string]any{"block": "nearest"})
		}
	})
}

func (h *History) startJournalResize(ctx app.Context, event app.Event) {
	if h.compact || h.journalCollapsed {
		return
	}
	event.PreventDefault()
	h.resizingJournal = true
	h.resizeStartX = event.Get("clientX").Float()
	h.resizeStartWidth = h.journalWidth
}

func (h *History) workspaceMouseMove(ctx app.Context, event app.Event) {
	if !h.resizingJournal {
		return
	}
	event.PreventDefault()
	width := h.resizeStartWidth + int(h.resizeStartX-event.Get("clientX").Float())
	if width < minJournalWidth {
		width = minJournalWidth
	}
	if width > maxJournalWidth {
		width = maxJournalWidth
	}
	h.journalWidth = width
	ctx.Update()
}

func (h *History) workspaceMouseUp(_ app.Context, _ app.Event) {
	if !h.resizingJournal {
		return
	}
	h.resizingJournal = false
}
