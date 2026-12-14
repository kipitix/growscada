// Package history is the read-only operational past of a Project: a Player over
// a Checkpoint and Journal entries, with a time scale and a Journal side panel.
// It writes no Draft, setting or runtime state (ADR 0020, ADR 0023).
package history

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	recordv0 "github.com/kipitix/growscada/contract/record/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/livescene"
	"github.com/kipitix/growscada/internal/server/interface/ui/player"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

const (
	sceneStorageKey = "history:sceneID"
	playModeKey     = "history:playMode"

	journalPageSize     = 1000
	defaultJournalWidth = 320
	minJournalWidth     = 220
	maxJournalWidth     = 640
	// redrawInterval batches the redraws a burst of live entries asks for, as
	// the Player batches its own (ADR 0020).
	redrawInterval = 50 * time.Millisecond
)

// replaySource is the Player source with the cursor target History sets before
// each Start. The production implementation is player.ReplaySource.
type replaySource interface {
	player.Source
	ReplayTo(until int64, follow bool)
	Follow(follow bool)
}

// History shows one Project's operational past. Root chooses the Project in the
// main menu and announces it with SetProject; the component keeps following the
// live Journal even while another mode is visible.
type History struct {
	app.Compo

	compoCtx  app.Context
	mounted   bool
	shown     bool // Root sets it before rendering; only the shown mode takes keys.
	ThemeMode string
	client    *apiclient.Client
	projectID uuid.UUID
	content   *apiclient.ProjectClient

	newSource func(*apiclient.ProjectClient, func(recordv0.Entry), func(error)) replaySource

	// scrollJournalRow brings the Journal row of a position into view after the
	// redraw that paints it. The call needs the browser's DOM, so tests replace
	// it to observe the auto-scroll.
	scrollJournalRow func(position int64)

	player *player.Player
	source replaySource
	// entries is the loaded Journal window, strictly ordered by position. The
	// live tail and older pages merge into it; the server's global positions may
	// have gaps, so order is by Seq rather than by slice index.
	entries []recordv0.Entry
	cursor  int64
	live    int64
	loaded  bool
	loading bool
	loadErr string
	// loadErrSource says the notice came from the live tail's read, which the
	// next observed entry proves recovered; a window or Checkpoint failure keeps
	// its notice until that read is retried.
	loadErrSource bool

	selectedSceneID uuid.UUID
	playMode        playMode
	speed           int
	playing         bool
	playAnchor      time.Time
	playLast        time.Time
	playToken       uint64
	playScheduled   bool
	// retryDelay carries the Player's backoff across the new Player a reconnect
	// creates; startPlayer consumes it and a successful open resets it.
	retryDelay time.Duration
	after      func(time.Duration, func())
	now        func() time.Time

	journalWidth     int
	journalCollapsed bool
	// The Journal's filter narrows the loaded rows by kind and by the text of a
	// row. It is local view state, like the pane's width and collapse (ADR
	// 0024): it states no Version, is stored nowhere and touches no read.
	journalFilterOpen bool
	journalFilterText string
	journalFilterKind recordv0.EntryType
	// The combined/activity feeds (task 47): the mode switch, the activity
	// filters and the loaded Activity window with the active picture at the
	// cursor (server at for a past cursor, local synthesis at the live edge).
	feedMode             string
	feedFilterAction     recordv0.ActivityAction
	activityFilterAuthor string
	activityFilterScene  uuid.UUID
	activities           []recordv0.Activity
	activityState        recordv0.ActivityState
	activityBusy         bool
	activityPending      bool
	activityPollToken    uint64
	activityPollFunc     app.Func
	activityPollInterval app.Value
	pendingScene         uuid.UUID
	loadingEarlier       bool
	loadingAll           bool
	allLoaded            bool
	resizingJournal      bool
	resizeStartX         float64
	resizeStartWidth     int

	compact            bool
	onResize           app.Func
	onKeyDown          app.Func
	autoScrollPosition int64
	// scrubbing says the person is dragging the scale's scrubber and scrubValue
	// is where it stands; the scale follows the drag instead of the cursor
	// until the change commits it.
	scrubbing     bool
	scrubValue    int
	zoom          time.Duration
	generation    uint64
	redrawPending bool
}

func New(client *apiclient.Client) *History {
	return &History{
		client:       client,
		playMode:     playTime,
		speed:        1,
		journalWidth: defaultJournalWidth,
		now:          time.Now,
		scrollJournalRow: func(position int64) {
			row := app.Window().Get("document").Call("getElementById", journalRowID(position))
			if row.Truthy() {
				row.Call("scrollIntoView", map[string]any{"block": "nearest", "inline": "nearest"})
			}
		},
		newSource: func(project *apiclient.ProjectClient, observe func(recordv0.Entry), onError func(error)) replaySource {
			return player.NewReplaySource(project, observe, onError)
		},
	}
}

// SetShown says whether the mode is the one on screen; only that one takes the
// keyboard. Root sets it before rendering.
func (h *History) SetShown(shown bool) { h.shown = shown }

func (h *History) OnMount(ctx app.Context) {
	h.compoCtx, h.mounted = ctx, true
	ctx.ObserveState("theme", &h.ThemeMode)
	h.after = func(delay time.Duration, callback func()) {
		ctx.After(delay, func(app.Context) { callback() })
	}
	h.selectedSceneID = uiutil.LoadID(ctx, h.sceneKey())
	var stored string
	_ = ctx.LocalStorage().Get(playModeKey, &stored)
	if playMode(stored).valid() {
		h.playMode = playMode(stored)
	}
	h.watchWidth()
	h.listenKeys()
	h.openCurrent()
}

// OnDismount closes the Player and releases the browser listeners. Root keeps
// the mode mounted while it is hidden, so this is the end of the component's
// life rather than a mode switch.
func (h *History) OnDismount() {
	h.mounted = false
	h.stopActivityPolling()
	h.stopPlayback()
	h.stopPlayer()
	h.noResize()
	h.noKeys()
}

// update redraws the mode. A pending autoScrollPosition rides the redraw: once the
// frame has painted the Journal window, the row of the cursor is scrolled into
// view, so the tape follows the cursor through seeks, playing and the live
// tail. go-app calls a component's OnUpdate only when an exported field
// changes, which the mode's own updates never do — so the redraw owns the
// scroll rather than a lifecycle hook that never runs. Defer is what runs after
// the frame: After schedules a goroutine whose dispatch overtakes the very
// paint the scroll waits for, and the row is then not in the document yet.
func (h *History) update() {
	if !h.mounted {
		return
	}
	position := h.autoScrollPosition
	h.autoScrollPosition = 0
	h.compoCtx.Update()
	if position != 0 && !h.journalCollapsed {
		h.compoCtx.Defer(func(app.Context) { h.scrollJournalRow(position) })
	}
}

// SetProject shows the Project id (uuid.Nil: none). A new Project starts at its
// live edge; the cursor itself is never restored (task 45).
func (h *History) SetProject(id uuid.UUID) {
	if id == h.projectID {
		return
	}
	h.stopPlayback()
	h.stopPlayer()
	h.generation++
	h.projectID, h.content = id, nil
	if id != uuid.Nil {
		h.content = h.client.Project(id)
	}
	h.entries, h.cursor, h.live = nil, 0, 0
	h.activities, h.activityState = nil, recordv0.ActivityState{}
	h.pendingScene = uuid.Nil
	h.stopActivityPolling()
	h.loaded, h.loading, h.loadErr = false, false, ""
	h.loadingEarlier, h.loadingAll, h.allLoaded = false, false, false
	h.zoom, h.scrubbing, h.scrubValue = 0, false, 0
	h.autoScrollPosition = 0
	h.selectedSceneID = uuid.Nil
	if !h.mounted {
		return
	}
	h.selectedSceneID = uiutil.LoadID(h.compoCtx, h.sceneKey())
	h.openCurrent()
	// Root calls SetProject, so nothing marks this component for an update: a
	// removed Project would otherwise leave its frozen picture on the screen.
	h.compoCtx.Update()
}

func (h *History) sceneKey() string { return sceneStorageKey + ":" + h.projectID.String() }

// openCurrent reads the present starting state and the newest Journal window,
// then starts the Player at the live edge. The cursor follows entries that
// arrive while this first read is in flight.
func (h *History) openCurrent() {
	if !h.mounted || h.content == nil {
		return
	}
	h.stopPlayback()
	h.stopPlayer()
	h.generation++
	gen := h.generation
	h.loading, h.loaded, h.loadErr = true, false, ""
	h.loadingEarlier, h.loadingAll = false, false
	h.update()
	uiutil.Call(h.compoCtx, h.content.Operation, func(ctx app.Context, starting apiv0.OperationStateResponse) {
		if gen != h.generation {
			return
		}
		h.cursor, h.live = starting.Position, starting.Position
		h.startPlayer(starting, starting.Position, true)
		h.loadRecentPage(gen, max(0, starting.Position-journalPageSize))
		h.startActivityPolling(gen)
	}, func(ctx app.Context, err error) {
		if gen != h.generation {
			return
		}
		h.loading = false
		h.readFailed(ctx, err)
	})
}

// loadRecentPage reads the page of entries at the live edge: the Journal has no
// "before" query, so the read starts one window back and returns every entry
// after it. A short page means there is nothing newer, not that the Project has
// no older history; the ← button and Home load that on demand. Walking further
// back to fill a page would cost one request per 1000 global positions — the
// sequence is shared by every Project (ADR 0019) — on each mount and Now.
func (h *History) loadRecentPage(gen uint64, from int64) {
	uiutil.Call(h.compoCtx, func(c context.Context) ([]recordv0.Entry, error) {
		return h.content.Journal(c, from, journalPageSize)
	}, func(ctx app.Context, entries []recordv0.Entry) {
		if gen != h.generation {
			return
		}
		h.loadErr = ""
		h.mergeEntries(entries)
		h.loading, h.loaded = false, true
		// A window read that already covered the Project's first position is
		// the whole history; a fully loaded window stays whole across Now/End.
		h.allLoaded = h.allLoaded || from == 0
		// The first read starts at the live edge, where the window ends at the
		// cursor: without a scroll the cursor's row is the last one, out of
		// view at the bottom of the pane.
		h.autoScrollPosition = h.cursor
		h.refreshActivity(gen, true)
		h.update()
	}, func(ctx app.Context, err error) {
		if gen != h.generation {
			return
		}
		h.loading = false
		h.readFailed(ctx, err)
	})
}

// startAt reads the Checkpoint at position and replays the Journal from it to
// the cursor. A backward jump always gets a fresh Player: its model deliberately
// only moves forward, so merging an older Checkpoint into it would be ignored.
func (h *History) startAt(position int64, follow bool) {
	if !h.mounted || h.content == nil {
		return
	}
	h.stopPlayback()
	h.stopPlayer()
	h.generation++
	gen := h.generation
	h.loading, h.loadErr = true, ""
	h.loadingEarlier, h.loadingAll = false, false
	h.update()
	uiutil.Call(h.compoCtx, func(c context.Context) (apiv0.OperationStateResponse, error) {
		return h.content.OperationAt(c, position)
	}, func(ctx app.Context, starting apiv0.OperationStateResponse) {
		if gen != h.generation {
			return
		}
		h.cursor = position
		h.startPlayer(starting, position, follow)
		h.loading = false
		h.autoScrollPosition = position
		h.applyPendingScene()
		h.loadActivityState(gen, position)
		h.refreshActivity(gen, true)
		h.update()
	}, func(ctx app.Context, err error) {
		if gen != h.generation {
			return
		}
		h.loading = false
		h.readFailed(ctx, err)
	})
}

func (h *History) startPlayer(starting apiv0.OperationStateResponse, until int64, follow bool) {
	source := h.newSource(h.content, h.recordEntry, h.sourceError)
	source.ReplayTo(until, follow)
	h.source = source
	h.player = player.New(h.compoCtx, h.content, source).
		WithOnChange(func() {
			h.applyPendingScene()
			h.update()
		}).
		WithRetryDelay(h.retryDelay).
		WithReconnect(func() {
			// The Player already waited its delay and doubled it for the next
			// one: carry that into the new Player instead of starting at 2 s.
			if h.player != nil {
				h.retryDelay = h.player.RetryDelay()
			}
			h.startAt(h.cursor, h.cursor == h.live)
		})
	h.retryDelay = 0
	h.player.Start(starting)
}

func (h *History) stopPlayer() {
	if h.player != nil {
		h.player.Close()
		h.player = nil
	}
	h.source = nil
}

// seekTo moves to an entry. Forward moves inside the loaded window reuse the
// Player; backward moves and gaps read a Checkpoint. A user seek pauses playing.
func (h *History) seekTo(position int64, pause bool) {
	if position == h.cursor && h.player != nil {
		if pause {
			h.stopPlayback()
		}
		h.applyPendingScene()
		h.update()
		return
	}
	if pause {
		h.stopPlayback()
	}
	if position > h.cursor && h.player != nil && position >= h.player.Position() {
		from := h.player.Position()
		for _, entry := range h.entries {
			if entry.Seq > from && entry.Seq <= position {
				h.player.Apply(entry)
			}
		}
		if h.player.Position() >= position {
			h.applyPendingScene()
			h.setCursor(position)
			h.onCursorMoved(h.generation)
			if h.source != nil {
				h.source.Follow(position == h.live)
			}
			return
		}
	}
	h.startAt(position, position == h.live)
}

func (h *History) step(delta int) {
	if len(h.entries) == 0 {
		return
	}
	index := indexAtOrAfter(h.entries, h.cursor)
	if delta < 0 {
		if index > 0 {
			h.seekTo(h.entries[index-1].Seq, true)
			return
		}
		h.stepBack()
		return
	}
	if index < len(h.entries) && h.entries[index].Seq == h.cursor {
		index++
	}
	if index < len(h.entries) {
		h.seekTo(h.entries[index].Seq, true)
	}
}

// stepBack loads the page before the oldest entry and steps to it: the arrow
// walks the Project's Journal, not only the window loaded so far.
func (h *History) stepBack() {
	if h.allLoaded || h.loadingEarlier || len(h.entries) == 0 || h.entries[0].Seq <= 0 {
		return
	}
	oldest := h.entries[0].Seq
	h.loadEarlier(func() {
		if len(h.entries) > 0 && h.entries[0].Seq < oldest {
			h.step(-1)
		}
	})
}

// home goes to the first entry of the Project's retained history, loading the
// pages before the loaded window when the scale is not whole yet.
func (h *History) home() {
	// A page in flight owns the continuation and will reach the first entry
	// itself; seeking now would bump the generation and drop that load.
	if len(h.entries) == 0 || h.loadingEarlier {
		return
	}
	h.stopPlayback()
	h.loadAllEarlier(func() {
		if len(h.entries) > 0 {
			h.seekTo(h.entries[0].Seq, true)
		}
	})
}

func (h *History) setCursor(position int64) {
	h.cursor = position
	h.autoScrollPosition = position
	h.update()
}

// recordEntry merges one entry into the loaded window. A cursor at the live
// edge follows it; a paused cursor stays put while the edge advances.
func (h *History) recordEntry(entry recordv0.Entry) {
	if entry.ProjectID != uuid.Nil && entry.ProjectID != h.projectID {
		return
	}
	// An entry that arrives proves the live tail's read answers again only when
	// the tail asked: a failed window or Checkpoint read keeps its notice and
	// Retry until that read itself succeeds.
	if h.loadErrSource {
		h.loadErr, h.loadErrSource = "", false
	}
	following := h.cursor == h.live
	h.mergeEntries([]recordv0.Entry{entry})
	// Observing an entry is a successful Journal read: the window has content
	// even when its first page read failed, so Play is not locked out.
	h.loaded = true
	if entry.Seq > h.live {
		h.live = entry.Seq
	}
	if following && entry.Seq > h.cursor {
		h.cursor = entry.Seq
		h.autoScrollPosition = entry.Seq
		if h.cursor == h.live {
			h.recomputeLocalActivityState()
		}
	}
	h.scheduleRedraw()
	if h.mounted && h.content != nil {
		h.refreshActivity(h.generation, true)
	}
}

// scheduleRedraw asks for one redraw per burst of entries, not one per entry:
// a busy live tail must not repaint the scale and the Journal for each write.
func (h *History) scheduleRedraw() {
	if !h.mounted || h.redrawPending {
		return
	}
	h.redrawPending = true
	h.after(redrawInterval, func() {
		h.redrawPending = false
		h.update()
	})
}

// indexAtOrAfter returns the first entry at or after position.
func indexAtOrAfter(entries []recordv0.Entry, position int64) int {
	return sort.Search(len(entries), func(i int) bool { return entries[i].Seq >= position })
}

// indexAfter returns the first entry after position. Journal positions are
// integers, so the entry after position is the entry at or after position+1 —
// one search, not a second predicate of its own.
func indexAfter(entries []recordv0.Entry, position int64) int {
	return indexAtOrAfter(entries, position+1)
}

func (h *History) mergeEntries(entries []recordv0.Entry) {
	for _, entry := range entries {
		size := len(h.entries)
		if size == 0 || entry.Seq > h.entries[size-1].Seq {
			h.entries = append(h.entries, entry)
			continue
		}
		index := indexAtOrAfter(h.entries, entry.Seq)
		if index < len(h.entries) && h.entries[index].Seq == entry.Seq {
			continue
		}
		h.entries = append(h.entries, recordv0.Entry{})
		copy(h.entries[index+1:], h.entries[index:])
		h.entries[index] = entry
	}
}

func (h *History) sourceError(err error) {
	h.loadErr, h.loadErrSource = err.Error(), true
	h.update()
}

func (h *History) readFailed(ctx app.Context, err error) {
	if errors.Is(err, apiclient.ErrNotFound) {
		ctx.NewActionWithValue(uiutil.ActionProjectGone, h.projectID)
		return
	}
	h.loadErr, h.loadErrSource = err.Error(), false
	uiutil.ShowError(ctx, err)
	h.update()
}

// retry rereads what failed: the cursor shown, never the present, so a paused
// past is not lost to a transient failure. A failure of the first read left the
// Journal window unloaded, so that one starts over from the present instead.
func (h *History) retry() {
	if !h.loaded {
		h.openCurrent()
		return
	}
	if h.live > 0 {
		h.startAt(h.cursor, h.cursor == h.live)
		return
	}
	h.openCurrent()
}

func (h *History) chooseScene(ctx app.Context, sceneID uuid.UUID) {
	if sceneID == h.selectedSceneID {
		return
	}
	h.selectedSceneID = sceneID
	uiutil.StoreID(ctx, h.sceneKey(), sceneID)
	h.update()
}

func (h *History) Render() app.UI {
	if h.content == nil {
		return uiutil.NoProject()
	}
	return app.Div().
		Attr("data-history", "true").
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("flex", "1").
		Style("min-width", "0").
		Style("min-height", "0").
		Style("border", "1px solid var(--border)").
		Body(
			h.renderControls(),
			h.renderNotice(),
			h.renderWorkspace(),
			h.renderTimeline(),
		)
}

func (h *History) renderNotice() app.UI {
	if h.loadErr == "" {
		return app.Div()
	}
	return app.Div().
		Attr("role", "alert").
		Style("display", "flex").
		Style("align-items", "center").
		Style("gap", "8px").
		Style("padding", "6px 10px").
		Style("background", "var(--error-bg)").
		Style("color", "var(--error)").
		Style("font-size", "12px").
		Body(
			app.Span().Style("flex", "1").Text(h.loadErr),
			uiutil.Button("Retry", "", true, "Read History again", uiutil.ButtonBar,
				func(app.Context, app.Event) { h.retry() }),
		)
}

func (h *History) renderWorkspace() app.UI {
	var view player.View
	if h.player != nil {
		view = h.player.View()
	}
	content := h.renderSceneArea(view)
	if h.compact {
		return app.Div().
			Style("display", "flex").
			Style("flex-direction", "column").
			Style("flex", "1").
			Style("min-height", "0").
			Body(content, h.renderJournal(view))
	}
	return app.Div().
		Style("display", "flex").
		Style("flex", "1").
		Style("min-height", "0").
		OnMouseMove(h.workspaceMouseMove).
		OnMouseUp(h.workspaceMouseUp).
		Body(
			app.Div().Style("display", "flex").Style("flex", "1").
				Style("min-width", "0").Style("min-height", "0").Body(content),
			h.renderJournal(view),
		)
}

func (h *History) renderSceneArea(view player.View) app.UI {
	if h.loading && !view.Deployed() {
		return app.Div().
			Style("flex", "1").
			Style("display", "flex").
			Style("align-items", "center").
			Style("justify-content", "center").
			Style("color", "var(--text-muted)").
			Text("Loading history…")
	}
	if !view.Deployed() {
		if h.loadErr != "" {
			// The notice above already says the read failed; "not deployed"
			// would name a state nobody observed.
			return app.Div()
		}
		return h.renderNotDeployed()
	}
	selected := resolveScene(view.Scenes, h.selectedSceneID)
	return app.Div().
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("flex", "1").
		Style("min-width", "0").
		Style("min-height", "0").
		Body(
			h.renderDeploymentBar(view.Deployment),
			h.renderSceneTabs(view, selected),
			h.renderScene(view, selected),
		)
}

func (h *History) renderDeploymentBar(deployment *apiv0.DeploymentResponse) app.UI {
	if deployment == nil {
		return app.Div()
	}
	return app.Div().
		Attr("data-history-deployment", strconv.Itoa(deployment.Number)).
		Style("flex-shrink", "0").
		Style("padding", "4px 10px").
		Style("border-bottom", "1px solid var(--border-subtle)").
		Style("background", "var(--bg-elevated)").
		Style("color", "var(--text-2)").
		Style("font-size", "12px").
		Text(uiutil.DeploymentText(deployment.Number, deployment.Cause, deployment.RolledBackFrom, deployment.SavedStateNumber))
}

func (h *History) renderSceneTabs(view player.View, selected uuid.UUID) app.UI {
	tabs := make([]app.UI, 0, len(view.Scenes))
	for _, scene := range view.Scenes {
		scene := scene
		active := selected == scene.ID
		bg, border, color, weight := "var(--bg-hover)", "2px solid transparent", "var(--text-2)", "normal"
		if active {
			bg, border, color, weight = "var(--bg)", "2px solid var(--accent)", "var(--accent)", "600"
		}
		labels := []app.UI{app.Span().Text(scene.Name)}
		if summary := uiutil.PresenceSummary(h.activitySceneAuthors(scene.ID)); summary != "" {
			labels = append(labels, app.Span().
				Attr("data-scene-presence", scene.ID.String()).
				Style("margin-left", "6px").
				Style("padding", "0 5px").
				Style("border-radius", "8px").
				Style("font-size", "10px").
				Style("font-weight", "600").
				Style("color", "#fff").
				Style("background", "var(--accent)").
				Text(summary))
		}
		tabs = append(tabs, app.Div().
			Attr("role", "tab").
			Attr("aria-selected", active).
			Style("display", "inline-flex").
			Style("align-items", "center").
			Style("padding", "6px 14px").
			Style("font-size", "13px").
			Style("cursor", "pointer").
			Style("background", bg).
			Style("border-right", "1px solid var(--border)").
			Style("border-bottom", border).
			Style("color", color).
			Style("font-weight", weight).
			Style("white-space", "nowrap").
			Body(labels...).
			OnClick(func(ctx app.Context, _ app.Event) { h.chooseScene(ctx, scene.ID) },
				app.EventScope(scene.ID.String())))
	}
	return app.Div().
		Attr("role", "tablist").
		Style("display", "flex").
		Style("flex-shrink", "0").
		Style("overflow-x", "auto").
		Style("border-bottom", "1px solid var(--border)").
		Style("background", "var(--bg-elevated)").
		Body(tabs...)
}

func (h *History) renderScene(view player.View, selected uuid.UUID) app.UI {
	scene, ok := uiutil.FindByID(view.Scenes, selected, uiutil.SceneID)
	if !ok {
		return app.Div().
			Style("flex", "1").
			Style("display", "flex").
			Style("align-items", "center").
			Style("justify-content", "center").
			Style("color", "var(--text-muted)").
			Style("font-size", "14px").
			Text("No scenes to show")
	}
	widgets := view.Widgets(scene.ID)
	overlays, sceneHover := h.activityOverlays(scene.ID)
	return &livescene.View{
		Scene:       scene,
		Widgets:     widgets,
		WidgetTypes: view.WidgetTypes,
		Tags: livescene.SceneTags(widgets, func(id uuid.UUID) (apiv0.TagResponse, bool) {
			tag, ok := view.Tags[id]
			return tag, ok
		}),
		Connected:  view.Connected,
		Theme:      h.ThemeMode,
		Overlays:   overlays,
		SceneHover: sceneHover,
	}
}

func (h *History) renderNotDeployed() app.UI {
	return app.Div().
		Attr("data-history-not-deployed", "true").
		Style("flex", "1").
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("align-items", "center").
		Style("justify-content", "center").
		Style("gap", "6px").
		Style("color", "var(--text-muted)").
		Body(
			app.Div().Style("font-size", "15px").Style("font-weight", "600").
				Text("Project is not deployed"),
			app.Div().Style("font-size", "13px").
				Text("History begins with the Project's first Deployment."),
		)
}

func resolveScene(scenes []apiv0.SceneResponse, selected uuid.UUID) uuid.UUID {
	if _, ok := uiutil.FindByID(scenes, selected, uiutil.SceneID); ok {
		return selected
	}
	if len(scenes) > 0 {
		return scenes[0].ID
	}
	return uuid.Nil
}

// entryTime parses the Journal's RFC 3339 timestamp. A malformed stored value
// sorts at zero; the record contract guarantees the form, and tolerance here
// keeps one bad row from breaking the whole scale.
func entryTime(entry recordv0.Entry) time.Time {
	at, _ := time.Parse(time.RFC3339Nano, entry.Timestamp)
	return at
}
