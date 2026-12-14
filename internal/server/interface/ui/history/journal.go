package history

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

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
		// A row's summary is nowrap: without this, the widest summary sets the
		// panel's min-content width, so the panel grows past the pane and the
		// whole screen overflows.
		Style("min-width", "0").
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
					historySelect().
						Attr("data-history-feed-mode", "true").
						Attr("id", "gs-history-feed-mode").
						Attr("name", "history-feed-mode").
						Attr("aria-label", "Feed").
						Body(
							app.Option().Value("both").Selected(h.effectiveFeedMode() == "both").Text("Both"),
							app.Option().Value("journal").Selected(h.effectiveFeedMode() == "journal").Text("Journal"),
							app.Option().Value("actions").Selected(h.effectiveFeedMode() == "actions").Text("Actions"),
						).
						OnChange(func(ctx app.Context, _ app.Event) {
							h.setFeedMode(ctx.JSSrc().Get("value").String())
						}),
					uiutil.IconButton(uiutil.IconFilter(), h.journalFilterIconKind(), true,
						h.journalFilterTitle(), uiutil.ButtonBar,
						func(app.Context, app.Event) { h.toggleJournalFilter() }).
						Attr("data-history-journal-filter-toggle", "true"),
					uiutil.Button("Hide", "", true, "Hide the Journal panel", uiutil.ButtonBar,
						func(app.Context, app.Event) { h.toggleJournal() }),
				),
			h.renderJournalFilter(view),
			app.Div().
				Attr("data-history-journal-list", "true").
				Style("flex", "1").
				Style("min-width", "0").
				Style("min-height", "0").
				Style("overflow-y", "auto").
				// The rows cut their summary with an ellipsis instead of
				// widening the pane, as a Journal row never scrolls sideways.
				Style("overflow-x", "hidden").
				Body(h.renderFeedRows(view)...),
		)
	if h.compact {
		return app.Div().
			Attr("data-history-journal", "true").
			Style("display", "flex").
			Style("flex-direction", "column").
			// The pane takes two fifths of the workspace but never more than it
			// has: with a fixed minimum it spilled over the time scale on a
			// short screen, and the scale painted over its rows.
			Style("flex-shrink", "1").
			Style("height", "40%").
			Style("min-height", "0").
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
	h.update()
}

// renderJournalFilter is the row under the Journal's header: the kind of the
// entries and a text over the row's summary. It narrows the loaded window
// alone — the scale, the cursor and the playback stay whole.
func (h *History) renderJournalFilter(view player.View) app.UI {
	if !h.journalFilterOpen {
		return app.Div()
	}
	return app.Div().
		Attr("data-history-journal-filter", "true").
		Style("display", "flex").
		Style("align-items", "center").
		Style("gap", "6px").
		Style("padding", "4px 8px").
		Style("border-bottom", "1px solid var(--border)").
		Body(
			historySelect().
				Attr("data-history-journal-filter-kind", "true").
				Attr("id", "gs-journal-filter-kind").
				Attr("name", "journal-filter-kind").
				Attr("aria-label", "Filter the journal or activity by kind").
				Body(
					app.Option().Value("").Selected(h.journalFilterKind == "" && h.feedFilterAction == "").Text("All kinds"),
					app.Option().Value(string(recordv0.EntryTypeDeployment)).
						Selected(h.journalFilterKind == recordv0.EntryTypeDeployment && h.feedFilterAction == "").Text("Deployments"),
					app.Option().Value(string(recordv0.EntryTypeTagState)).
						Selected(h.journalFilterKind == recordv0.EntryTypeTagState && h.feedFilterAction == "").Text("Tag states"),
					app.Option().Value("action:"+string(recordv0.ActivityActionHoverEnter)).
						Selected(h.feedFilterAction == recordv0.ActivityActionHoverEnter).Text("Hover enter"),
					app.Option().Value("action:"+string(recordv0.ActivityActionHoverLeave)).
						Selected(h.feedFilterAction == recordv0.ActivityActionHoverLeave).Text("Hover leave"),
					app.Option().Value("action:"+string(recordv0.ActivityActionSelect)).
						Selected(h.feedFilterAction == recordv0.ActivityActionSelect).Text("Select"),
					app.Option().Value("action:"+string(recordv0.ActivityActionDeselect)).
						Selected(h.feedFilterAction == recordv0.ActivityActionDeselect).Text("Deselect"),
					app.Option().Value("action:"+string(recordv0.ActivityActionOpenScene)).
						Selected(h.feedFilterAction == recordv0.ActivityActionOpenScene).Text("Open scene"),
				).
				OnChange(func(ctx app.Context, _ app.Event) {
					value := ctx.JSSrc().Get("value").String()
					if action, ok := strings.CutPrefix(value, "action:"); ok {
						h.feedFilterAction = recordv0.ActivityAction(action)
						h.journalFilterKind = ""
					} else {
						h.journalFilterKind = recordv0.EntryType(value)
						h.feedFilterAction = ""
					}
					h.update()
				}),
			app.Input().
				Attr("data-history-journal-filter-text", "true").
				Attr("id", "gs-journal-filter-text").
				Attr("name", "journal-filter-text").
				Attr("aria-label", "Filter the Journal by name or value").
				Attr("placeholder", "Name or value").
				Type("text").
				Value(h.journalFilterText).
				Style("flex", "1").
				Style("min-width", "0").
				Style("min-height", "30px").
				Style("box-sizing", "border-box").
				Style("padding", "3px 6px").
				Style("font-size", "12px").
				Style("border", "1px solid var(--border-input)").
				Style("border-radius", "4px").
				Style("background", "var(--input-bg)").
				Style("color", "var(--text)").
				OnInput(func(ctx app.Context, _ app.Event) {
					h.journalFilterText = ctx.JSSrc().Get("value").String()
					h.update()
				}).
				OnKeyDown(func(ctx app.Context, e app.Event) {
					if e.Get("key").String() == "Escape" {
						h.journalFilterText = ""
						h.update()
					}
				}),
			app.Input().
				Attr("data-history-journal-filter-author", "true").
				Attr("id", "gs-journal-filter-author").
				Attr("name", "journal-filter-author").
				Attr("aria-label", "Filter by author").
				Attr("placeholder", "Author").
				Type("text").
				Value(h.activityFilterAuthor).
				Style("width", "90px").
				Style("min-height", "30px").
				Style("box-sizing", "border-box").
				Style("padding", "3px 6px").
				Style("font-size", "12px").
				Style("border", "1px solid var(--border-input)").
				Style("border-radius", "4px").
				Style("background", "var(--input-bg)").
				Style("color", "var(--text)").
				OnInput(func(ctx app.Context, _ app.Event) {
					h.activityFilterAuthor = ctx.JSSrc().Get("value").String()
					h.update()
				}),
			historySelect().
				Attr("data-history-journal-filter-scene", "true").
				Attr("id", "gs-journal-filter-scene").
				Attr("name", "journal-filter-scene").
				Attr("aria-label", "Filter by scene").
				Body(append([]app.UI{app.Option().Value("").Selected(h.activityFilterScene == uuid.Nil).Text("All scenes")},
					func() []app.UI {
						options := make([]app.UI, 0, len(view.Scenes))
						for _, scene := range view.Scenes {
							options = append(options, app.Option().Value(scene.ID.String()).
								Selected(h.activityFilterScene == scene.ID).Text(scene.Name))
						}
						return options
					}()...)...).
				OnChange(func(ctx app.Context, _ app.Event) {
					raw := ctx.JSSrc().Get("value").String()
					parsed, err := uuid.Parse(raw)
					if err != nil {
						parsed = uuid.Nil
					}
					h.activityFilterScene = parsed
					h.update()
				}),
			uiutil.IconButton(uiutil.IconClose(), "ghost", h.journalFilterActive(),
				"Clear the Journal filter", uiutil.ButtonBar,
				func(app.Context, app.Event) { h.clearJournalFilter() }).
				Attr("data-history-journal-filter-clear", "true"),
		)
}

func (h *History) toggleJournalFilter() {
	h.journalFilterOpen = !h.journalFilterOpen
	h.update()
}

func (h *History) clearJournalFilter() {
	h.journalFilterText, h.journalFilterKind = "", ""
	h.feedFilterAction, h.activityFilterAuthor, h.activityFilterScene = "", "", uuid.Nil
	h.update()
}

// journalFilterActive says whether the filter narrows anything.
func (h *History) journalFilterActive() bool {
	return strings.TrimSpace(h.journalFilterText) != "" || h.journalFilterKind != "" || h.activityFilterActive()
}

func (h *History) journalFilterIconKind() string {
	if h.journalFilterActive() {
		return "accent"
	}
	return ""
}

func (h *History) journalFilterTitle() string {
	if h.journalFilterActive() {
		return "Filter the Journal (on)"
	}
	return "Filter the Journal"
}

// filteredJournalEntries narrows the loaded window by the filter, keeping the
// entries in their order. The text is matched against the row's own summary,
// so what a person reads is what the filter looks at.
func (h *History) filteredJournalEntries(view player.View) []recordv0.Entry {
	// Activity-only filters (action, author, Scene) cannot match a Journal
	// entry: a combined feed narrowed by one shows Activity rows alone.
	if h.activityFilterActive() {
		return nil
	}
	if !h.journalFilterActive() {
		return h.entries
	}
	text := strings.ToLower(strings.TrimSpace(h.journalFilterText))
	matches := make([]recordv0.Entry, 0, len(h.entries))
	for _, entry := range h.entries {
		if h.journalFilterKind != "" && entry.Type != h.journalFilterKind {
			continue
		}
		if text != "" && !strings.Contains(strings.ToLower(journalSummary(entry, view)), text) {
			continue
		}
		matches = append(matches, entry)
	}
	return matches
}

func (h *History) renderJournalRows(view player.View) []app.UI {
	entries := h.filteredJournalEntries(view)
	if len(entries) == 0 {
		return []app.UI{h.renderJournalEmpty()}
	}
	index := indexAtOrAfter(entries, h.cursor)
	start := index - journalWindow/2
	if start < 0 {
		start = 0
	}
	end := start + journalWindow
	if end > len(entries) {
		end = len(entries)
		start = end - journalWindow
		if start < 0 {
			start = 0
		}
	}
	rows := make([]app.UI, 0, end-start)
	for _, entry := range entries[start:end] {
		rows = append(rows, h.renderJournalEntryRow(entry, view))
	}
	return rows
}

// renderFeedRows renders the right pane's list for the selected feed shape:
// the combined chronology of Journal and Activity, the Journal alone or the
// Activity alone, with the same filters and a window of journalWindow rows
// around the cursor.
func (h *History) renderFeedRows(view player.View) []app.UI {
	mode := h.effectiveFeedMode()
	if mode == "journal" {
		return h.renderJournalRows(view)
	}
	activities := h.filteredActivities(view)
	if mode == "actions" {
		if len(activities) == 0 {
			return []app.UI{h.renderJournalEmpty()}
		}
		return h.renderActivityWindow(activities, view)
	}
	entries := h.filteredJournalEntries(view)
	if len(entries) == 0 && len(activities) == 0 {
		return []app.UI{h.renderJournalEmpty()}
	}
	type feedItem struct {
		at       time.Time
		entry    *recordv0.Entry
		activity *recordv0.Activity
	}
	items := make([]feedItem, 0, len(entries)+len(activities))
	for i := range entries {
		entry := entries[i]
		items = append(items, feedItem{at: entryTime(entry), entry: &entry})
	}
	for i := range activities {
		activity := activities[i]
		items = append(items, feedItem{at: activityTime(activity), activity: &activity})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].at.Before(items[j].at) })
	if len(items) > journalWindow {
		cursorAt := h.positionTime(h.cursor)
		index := sort.Search(len(items), func(i int) bool { return !items[i].at.Before(cursorAt) })
		start := index - journalWindow/2
		if start < 0 {
			start = 0
		}
		end := start + journalWindow
		if end > len(items) {
			end = len(items)
			start = end - journalWindow
			if start < 0 {
				start = 0
			}
		}
		items = items[start:end]
	}
	rows := make([]app.UI, 0, len(items))
	for _, item := range items {
		if item.entry != nil {
			rows = append(rows, h.renderJournalEntryRow(*item.entry, view))
		} else if item.activity != nil {
			rows = append(rows, h.renderActivityRow(*item.activity, view))
		}
	}
	return rows
}

func (h *History) renderActivityWindow(activities []recordv0.Activity, view player.View) []app.UI {
	start := 0
	index := sort.Search(len(activities), func(i int) bool { return activities[i].AtPosition >= h.cursor })
	start = index - journalWindow/2
	if start < 0 {
		start = 0
	}
	end := start + journalWindow
	if end > len(activities) {
		end = len(activities)
		start = end - journalWindow
		if start < 0 {
			start = 0
		}
	}
	rows := make([]app.UI, 0, end-start)
	for _, activity := range activities[start:end] {
		rows = append(rows, h.renderActivityRow(activity, view))
	}
	return rows
}

func (h *History) renderActivityRow(activity recordv0.Activity, view player.View) app.UI {
	active := activity.AtPosition == h.cursor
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
				Text(activityTime(activity).Format("15:04:05")),
			app.Span().
				Attr("data-activity-action", string(activity.Action)).
				Attr("title", string(activity.Action)).
				Style("flex-shrink", "0").
				Style("width", "8px").
				Style("height", "8px").
				Style("border-radius", "50%").
				Style("background", uiutil.AuthorColor(activity.Actor)),
			app.Span().
				Style("flex", "1").
				Style("min-width", "0").
				Style("overflow", "hidden").
				Style("text-overflow", "ellipsis").
				Style("white-space", "nowrap").
				Text(activitySummary(activity, view)),
		)
	return uiutil.ButtonWithContent(content, kind, true,
		fmt.Sprintf("Jump to Activity #%d", activity.Seq), uiutil.ButtonRow,
		func(app.Context, app.Event) { h.seekToActivity(activity) },
		app.EventScope(fmt.Sprintf("activity-%d", activity.Seq))).
		Attr("data-activity-seq", fmt.Sprint(activity.Seq)).
		Attr("data-activity-position", fmt.Sprint(activity.AtPosition)).
		Attr("aria-current", strconv.FormatBool(active)).
		Style("display", "flex").
		Style("width", "100%").
		Style("text-align", "left")
}

func (h *History) renderJournalEntryRow(entry recordv0.Entry, view player.View) app.UI {
	active := entry.Seq == h.cursor
	// A row at or before the cursor has already been played: its entry is
	// applied to the picture shown. The rows past the cursor are still ahead
	// of the playhead, so they are dimmed until playing or a seek reaches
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
			journalTypeIcon(entry.Type),
			app.Span().
				Style("flex", "1").
				Style("min-width", "0").
				Style("overflow", "hidden").
				Style("text-overflow", "ellipsis").
				Style("white-space", "nowrap").
				Text(journalSummary(entry, view)),
		)
	return uiutil.ButtonWithContent(content, kind, true,
		fmt.Sprintf("Jump to Journal entry #%d", entry.Seq), uiutil.ButtonRow,
		func(app.Context, app.Event) { h.seekTo(entry.Seq, true) },
		app.EventScope(strconv.FormatInt(entry.Seq, 10))).
		Attr("data-journal-position", fmt.Sprint(entry.Seq)).
		Attr("data-journal-played", strconv.FormatBool(played)).
		Attr("id", journalRowID(entry.Seq)).
		Attr("aria-current", strconv.FormatBool(active)).
		Style("display", "flex").
		Style("width", "100%").
		Style("opacity", journalRowOpacity(played)).
		Style("text-align", "left")
}

// journalRowID is the DOM id of a Journal row: the auto-scroll finds the row of
// a position by it, so the id is made in one place.
func journalRowID(seq int64) string {
	return fmt.Sprintf("gs-journal-%d", seq)
}

// journalRowOpacity dims a Journal row the playhead has not reached yet, so the
// played and the unplayed rows of the loaded window read apart at a glance.
func journalRowOpacity(played bool) string {
	if played {
		return "1"
	}
	return "0.5"
}

// renderJournalEmpty is the pane's answer when nothing shows: no entry is
// loaded at all, or the filter kept none of them. A filter that matched nothing
// in the loaded window offers to widen it to the whole retained history, since
// a sparse kind such as the Deployments lies far behind the live edge.
func (h *History) renderJournalEmpty() app.UI {
	message := "No Journal entries loaded."
	if h.journalFilterActive() {
		if h.effectiveFeedMode() == "actions" {
			message = "No activities match the filter."
		} else {
			message = "No Journal entries match the filter."
		}
		if h.loadingAll {
			message = "Searching the whole history…"
		}
	}
	body := []app.UI{app.Span().Text(message)}
	if h.journalFilterActive() && !h.allLoaded && !h.loadingAll && !h.loadingEarlier {
		body = append(body, uiutil.Button("Search all history", "", true,
			"Load every retained Journal entry and filter it", uiutil.ButtonRow,
			func(app.Context, app.Event) { h.zoomAll() }))
	}
	return app.Div().
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("align-items", "flex-start").
		Style("gap", "8px").
		Style("padding", "10px").
		Style("font-size", "12px").
		Style("color", "var(--text-muted)").
		Body(body...)
}

func journalSummary(entry recordv0.Entry, view player.View) string {
	switch entry.Type {
	case recordv0.EntryTypeDeployment:
		return uiutil.RecordDeploymentText(entry.Deployment)
	case recordv0.EntryTypeTagState:
		if entry.TagState == nil {
			return "Tag state"
		}
		var name string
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

// journalTypeIcon is the kind of an entry as a picture: the word would take
// the room a row needs for its summary. The type's name stays the hover and
// the accessible text of the icon.
func journalTypeIcon(entryType recordv0.EntryType) app.UI {
	icon := uiutil.IconTagState()
	if entryType == recordv0.EntryTypeDeployment {
		icon = uiutil.IconDeploy()
	}
	name := string(entryType)
	return app.Span().
		Attr("data-journal-type", name).
		Attr("role", "img").
		Attr("aria-label", name).
		Attr("title", name).
		Style("display", "inline-flex").
		Style("align-items", "center").
		Style("flex-shrink", "0").
		Style("color", journalColor(entryType)).
		Body(icon)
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
	if event.Get("buttons").Int() == 0 {
		// The mouseup landed outside the workspace: the drag is over.
		h.resizingJournal = false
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
	h.update()
}

func (h *History) workspaceMouseUp(_ app.Context, _ app.Event) {
	if !h.resizingJournal {
		return
	}
	h.resizingJournal = false
}
