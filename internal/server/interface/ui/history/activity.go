package history

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	recordv0 "github.com/kipitix/growscada/contract/record/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/livescene"
	"github.com/kipitix/growscada/internal/server/interface/ui/player"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

const (
	activityPageSize       = 1000
	activityPollEvery      = 2 * time.Second
	activityHoverCap       = 10 * time.Second
	activitySceneCap       = 5 * time.Minute
	activityFallbackWindow = 24 * time.Hour
)

func (h *History) currentTime() time.Time {
	if h.now != nil {
		return h.now()
	}
	return time.Now()
}

func (h *History) effectiveFeedMode() string {
	switch h.feedMode {
	case "journal", "actions":
		return h.feedMode
	default:
		return "both"
	}
}

func (h *History) setFeedMode(mode string) {
	if mode != "both" && mode != "journal" && mode != "actions" {
		return
	}
	h.feedMode = mode
	h.update()
}

// startActivityPolling starts the short 2 s poll of the Activity at the live
// edge (task 47): Activity writes no Journal position, so the Journal stream
// alone does not notify History of a new action. The token drops the poll of
// a replaced Project or a closed screen.
func (h *History) startActivityPolling(gen uint64) {
	h.stopActivityPolling()
	window := app.Window()
	if !window.Get("setInterval").Truthy() {
		// The host UI test engine has no browser timer: tests drive
		// refreshActivity directly, as they do with EventSource.
		return
	}
	h.activityPollToken++
	token := h.activityPollToken
	h.activityPollFunc = app.FuncOf(func(app.Value, []app.Value) any {
		h.compoCtx.Dispatch(func(app.Context) {
			if token != h.activityPollToken || gen != h.generation || !h.mounted {
				return
			}
			h.refreshActivity(gen, true)
		})
		return nil
	})
	h.activityPollInterval = window.Call("setInterval", h.activityPollFunc, int(activityPollEvery/time.Millisecond))
}

// stopActivityPolling ends the browser 2 s poll; safe when none runs.
func (h *History) stopActivityPolling() {
	h.activityPollToken++
	window := app.Window()
	if h.activityPollFunc != nil {
		if h.activityPollInterval.Truthy() {
			window.Call("clearInterval", h.activityPollInterval)
		}
		h.activityPollFunc.Release()
		h.activityPollFunc = nil
		h.activityPollInterval = nil
	}
}

// activityWindowFrom is the start of the Activity page read for the loaded
// Journal window: the oldest loaded entry's time, or 24 h back before
// anything is loaded.
func (h *History) activityWindowFrom() time.Time {
	if len(h.entries) > 0 {
		if at := entryTime(h.entries[0]); !at.IsZero() {
			return at.Add(-time.Second)
		}
	}
	return h.currentTime().Add(-activityFallbackWindow)
}

// refreshActivity reads the Activity page of the loaded window and merges it
// into h.activities. At the live edge the active picture is synthesized
// locally from the page with the display caps; a paused past keeps the state
// read from the server at its cursor.
func (h *History) refreshActivity(gen uint64, silent bool) {
	if h.content == nil || !h.mounted || h.activityBusy {
		if h.activityBusy {
			h.activityPending = true
		}
		return
	}
	h.activityBusy = true
	from := h.activityWindowFrom()
	to := h.currentTime()
	project := h.content
	uiutil.Do(h.compoCtx, func(c context.Context) ([]recordv0.Activity, error) {
		return project.ActivityPage(c, from, to, activityPageSize)
	}, func(ctx app.Context, activities []recordv0.Activity, err error) {
		h.activityBusy = false
		if gen != h.generation || !h.mounted {
			return
		}
		if err != nil {
			if !silent {
				h.readFailed(ctx, err)
			}
		} else {
			h.mergeActivities(activities)
			if h.cursor == h.live {
				h.recomputeLocalActivityState()
			}
		}
		h.update()
		if h.activityPending {
			h.activityPending = false
			h.refreshActivity(gen, true)
		}
	})
}

func (h *History) mergeActivities(activities []recordv0.Activity) {
	for _, activity := range activities {
		if activity.ProjectID != uuid.Nil && activity.ProjectID != h.projectID {
			continue
		}
		size := len(h.activities)
		if size == 0 || activity.Seq > h.activities[size-1].Seq {
			h.activities = append(h.activities, activity)
			continue
		}
		index := sort.Search(len(h.activities), func(i int) bool { return h.activities[i].Seq >= activity.Seq })
		if index < len(h.activities) && h.activities[index].Seq == activity.Seq {
			continue
		}
		h.activities = append(h.activities, recordv0.Activity{})
		copy(h.activities[index+1:], h.activities[index:])
		h.activities[index] = activity
	}
}

// loadActivityState reads the server's active state at a past Journal
// position (GET …/activity?at=<position>), the authoritative source outside
// the loaded window.
func (h *History) loadActivityState(gen uint64, position int64) {
	if h.content == nil || !h.mounted {
		return
	}
	project := h.content
	uiutil.Do(h.compoCtx, func(c context.Context) (recordv0.ActivityState, error) {
		return project.ActivityStateAt(c, position)
	}, func(_ app.Context, state recordv0.ActivityState, err error) {
		if gen != h.generation || !h.mounted || h.cursor != position || err != nil {
			return
		}
		h.activityState = state
		h.update()
	})
}

func (h *History) onCursorMoved(gen uint64) {
	if h.cursor == h.live {
		h.recomputeLocalActivityState()
		h.refreshActivity(gen, true)
		return
	}
	h.loadActivityState(gen, h.cursor)
}

func (h *History) recomputeLocalActivityState() {
	h.activityState = synthesizeActivityState(h.projectID, h.cursor, h.currentTime(), h.entries, h.activities)
}

// synthesizeActivityState is the client mirror of the server's History read
// model for the live edge: it starts after the last deployment entry at or
// before cursor, applies the ordered Activity and caps an action whose end was
// lost (hover 10 s, selection/Scene 5 min).
func synthesizeActivityState(projectID uuid.UUID, cursor int64, atTime time.Time, entries []recordv0.Entry, activities []recordv0.Activity) recordv0.ActivityState {
	state := recordv0.ActivityState{
		Header:     recordv0.Header{SchemaVersion: recordv0.SchemaVersion()},
		ProjectID:  projectID,
		AtPosition: cursor,
		Scenes:     []recordv0.ActivityTarget{},
		Hovers:     []recordv0.ActivityTarget{},
		Selections: []recordv0.ActivityTarget{},
	}
	boundary := int64(0)
	for _, entry := range entries {
		if entry.Type == recordv0.EntryTypeDeployment && entry.Seq <= cursor && entry.Seq > boundary {
			boundary = entry.Seq
		}
	}
	type activeTarget struct {
		sceneID  uuid.UUID
		widgetID *uuid.UUID
		at       time.Time
	}
	type authorState struct {
		scene     uuid.UUID
		sceneAt   time.Time
		hover     *activeTarget
		selection *activeTarget
	}
	authors := make(map[string]*authorState)
	for _, activity := range activities {
		if activity.AtPosition < boundary || activity.AtPosition > cursor {
			continue
		}
		at, err := time.Parse(time.RFC3339, activity.Timestamp)
		if err != nil || at.After(atTime) {
			continue
		}
		author := authors[activity.Actor]
		if author == nil {
			author = &authorState{}
			authors[activity.Actor] = author
		}
		target := activeTarget{sceneID: activity.SceneID, widgetID: copyUUID(activity.WidgetID), at: at}
		match := func(current *activeTarget) bool {
			if current == nil || current.sceneID != target.sceneID {
				return false
			}
			if current.widgetID == nil || target.widgetID == nil {
				return current.widgetID == nil && target.widgetID == nil
			}
			return *current.widgetID == *target.widgetID
		}
		switch activity.Action {
		case recordv0.ActivityActionOpenScene:
			author.scene, author.sceneAt = activity.SceneID, at
			author.hover, author.selection = nil, nil
		case recordv0.ActivityActionHoverEnter:
			copied := target
			author.hover = &copied
		case recordv0.ActivityActionHoverLeave:
			if match(author.hover) {
				author.hover = nil
			}
		case recordv0.ActivityActionSelect:
			copied := target
			author.selection = &copied
		case recordv0.ActivityActionDeselect:
			if match(author.selection) {
				author.selection = nil
			}
		}
	}
	for actor, author := range authors {
		if author.scene != uuid.Nil && atTime.Sub(author.sceneAt) <= activitySceneCap {
			state.Scenes = append(state.Scenes, recordv0.ActivityTarget{Actor: actor, SceneID: author.scene})
		}
		if author.hover != nil && atTime.Sub(author.hover.at) <= activityHoverCap {
			state.Hovers = append(state.Hovers, recordv0.ActivityTarget{Actor: actor, SceneID: author.hover.sceneID, WidgetID: copyUUID(author.hover.widgetID)})
		}
		if author.selection != nil && atTime.Sub(author.selection.at) <= activitySceneCap {
			state.Selections = append(state.Selections, recordv0.ActivityTarget{Actor: actor, SceneID: author.selection.sceneID, WidgetID: copyUUID(author.selection.widgetID)})
		}
	}
	sortActivityTargets(state.Scenes)
	sortActivityTargets(state.Hovers)
	sortActivityTargets(state.Selections)
	return state
}

func copyUUID(id *uuid.UUID) *uuid.UUID {
	if id == nil {
		return nil
	}
	v := *id
	return &v
}

func sortActivityTargets(targets []recordv0.ActivityTarget) {
	sort.Slice(targets, func(i, j int) bool {
		if targets[i].Actor != targets[j].Actor {
			return targets[i].Actor < targets[j].Actor
		}
		if targets[i].SceneID != targets[j].SceneID {
			return targets[i].SceneID.String() < targets[j].SceneID.String()
		}
		left, right := "", ""
		if targets[i].WidgetID != nil {
			left = targets[i].WidgetID.String()
		}
		if targets[j].WidgetID != nil {
			right = targets[j].WidgetID.String()
		}
		return left < right
	})
}

func activityTime(activity recordv0.Activity) time.Time {
	at, _ := time.Parse(time.RFC3339Nano, activity.Timestamp)
	return at
}

// activitySceneAuthors lists the authors who opened sceneID at the cursor.
func (h *History) activitySceneAuthors(sceneID uuid.UUID) []uiutil.PresenceAuthor {
	names := make([]string, 0)
	for _, target := range h.activityState.Scenes {
		if target.SceneID == sceneID {
			names = append(names, target.Actor)
		}
	}
	return uiutil.PresenceAuthors(names)
}

// activityOverlays builds the scene overlay from the active state at the
// cursor: hover and selection per Widget, and Scene-level hovers.
func (h *History) activityOverlays(sceneID uuid.UUID) (map[uuid.UUID]livescene.Highlight, []uiutil.PresenceAuthor) {
	hoverNames := make(map[uuid.UUID][]string)
	selectionNames := make(map[uuid.UUID][]string)
	var sceneHoverNames []string
	for _, target := range h.activityState.Hovers {
		if target.SceneID != sceneID {
			continue
		}
		if target.WidgetID != nil {
			hoverNames[*target.WidgetID] = append(hoverNames[*target.WidgetID], target.Actor)
		} else {
			sceneHoverNames = append(sceneHoverNames, target.Actor)
		}
	}
	for _, target := range h.activityState.Selections {
		if target.SceneID != sceneID || target.WidgetID == nil {
			continue
		}
		selectionNames[*target.WidgetID] = append(selectionNames[*target.WidgetID], target.Actor)
	}
	overlays := make(map[uuid.UUID]livescene.Highlight)
	for widgetID, names := range hoverNames {
		highlight := overlays[widgetID]
		highlight.Hovers = uiutil.PresenceAuthors(names)
		overlays[widgetID] = highlight
	}
	for widgetID, names := range selectionNames {
		highlight := overlays[widgetID]
		highlight.Selections = uiutil.PresenceAuthors(names)
		overlays[widgetID] = highlight
	}
	return overlays, uiutil.PresenceAuthors(sceneHoverNames)
}

// filteredActivities narrows the loaded Activity window by the activity
// filters and the text (matched against the row's summary).
func (h *History) filteredActivities(view player.View) []recordv0.Activity {
	// A Journal entry type cannot match an Activity row: narrowing the feed to
	// Deployments or Tag states shows Journal entries alone.
	if h.journalFilterKind != "" {
		return []recordv0.Activity{}
	}
	text := strings.ToLower(strings.TrimSpace(h.journalFilterText))
	author := strings.ToLower(strings.TrimSpace(h.activityFilterAuthor))
	out := make([]recordv0.Activity, 0, len(h.activities))
	for _, activity := range h.activities {
		if h.feedFilterAction != "" && activity.Action != h.feedFilterAction {
			continue
		}
		if author != "" && !strings.Contains(strings.ToLower(activity.Actor), author) {
			continue
		}
		if h.activityFilterScene != uuid.Nil && activity.SceneID != h.activityFilterScene {
			continue
		}
		if text != "" && !strings.Contains(strings.ToLower(activitySummary(activity, view)), text) {
			continue
		}
		out = append(out, activity)
	}
	return out
}

// activityFilterActive says whether a feed filter narrows anything.
func (h *History) activityFilterActive() bool {
	return h.feedFilterAction != "" || strings.TrimSpace(h.activityFilterAuthor) != "" || h.activityFilterScene != uuid.Nil
}

func activityActionLabel(action recordv0.ActivityAction) string {
	switch action {
	case recordv0.ActivityActionHoverEnter:
		return "hover enter"
	case recordv0.ActivityActionHoverLeave:
		return "hover leave"
	case recordv0.ActivityActionSelect:
		return "select"
	case recordv0.ActivityActionDeselect:
		return "deselect"
	case recordv0.ActivityActionOpenScene:
		return "open scene"
	default:
		return string(action)
	}
}

func activitySummary(activity recordv0.Activity, view player.View) string {
	sceneName := "Scene " + shortID(activity.SceneID)
	if scene, ok := uiutil.FindByID(view.Scenes, activity.SceneID, uiutil.SceneID); ok && scene.Name != "" {
		sceneName = scene.Name
	}
	target := sceneName
	if activity.WidgetID != nil {
		widgetName := "Widget " + shortID(*activity.WidgetID)
		for _, widget := range view.Widgets(activity.SceneID) {
			if widget.ID == *activity.WidgetID && widget.Name != "" {
				widgetName = widget.Name
				break
			}
		}
		target = sceneName + " / " + widgetName
	}
	return activity.Actor + " · " + activityActionLabel(activity.Action) + " · " + target
}

// seekToActivity seeks to the position an action was recorded at; an
// open_scene row also moves the viewer to that Scene when the Deployment at
// that position has it.
func (h *History) seekToActivity(activity recordv0.Activity) {
	if activity.Action == recordv0.ActivityActionOpenScene && activity.SceneID != uuid.Nil {
		h.pendingScene = activity.SceneID
	}
	if activity.AtPosition > 0 {
		h.seekTo(activity.AtPosition, true)
	} else {
		h.applyPendingScene()
		h.update()
	}
}

// deploymentNumberAt returns the number of the latest deployment entry at or
// before position, or 0 when there is none.
func deploymentNumberAt(entries []recordv0.Entry, position int64) int {
	number := 0
	for _, entry := range entries {
		if entry.Seq > position {
			break
		}
		if entry.Type == recordv0.EntryTypeDeployment && entry.Deployment != nil && entry.Deployment.Number > number {
			number = entry.Deployment.Number
		}
	}
	return number
}

// applyPendingScene switches the viewer to the Scene an open_scene row named
// if the picture at the cursor has that Scene. While the Player still reads
// the Deployment document for the cursor, the pending Scene stays queued for
// the Player's next change callback.
func (h *History) applyPendingScene() {
	if h.pendingScene == uuid.Nil || h.player == nil {
		return
	}
	view := h.player.View()
	if expected := deploymentNumberAt(h.entries, h.cursor); expected > 0 &&
		(view.Deployment == nil || view.Deployment.Number < expected) {
		return
	}
	scene := h.pendingScene
	h.pendingScene = uuid.Nil
	if _, ok := uiutil.FindByID(view.Scenes, scene, uiutil.SceneID); !ok {
		return
	}
	h.selectedSceneID = scene
}
