package operation

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	recordv0 "github.com/kipitix/growscada/contract/record/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/livescene"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// presenceReport is one action waiting to be sent to POST …/activity. The
// queue sends one at a time, so open_scene always reaches the server before a
// hover or selection of that Scene.
type presenceReport struct {
	action   recordv0.ActivityAction
	sceneID  uuid.UUID
	widgetID *uuid.UUID
}

// presenceTarget is a local raw target reported by the pointer bridge, kept
// only to re-report the current Scene, hover and selection after reset or
// reconnect and to match a leave with the enter it ends.
type presenceTarget struct {
	sceneID  uuid.UUID
	widgetID *uuid.UUID
}

func cloneUUID(id *uuid.UUID) *uuid.UUID {
	if id == nil {
		return nil
	}
	v := *id
	return &v
}

func sameWidget(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func (t presenceTarget) equal(other presenceTarget) bool {
	return t.sceneID == other.sceneID && sameWidget(t.widgetID, other.widgetID)
}

// tabVisible reports whether the browser tab is visible; outside a browser
// (the UI tests' host engine) there is no document and nothing is hidden.
func tabVisible() bool {
	doc := app.Window().Get("document")
	if !doc.Truthy() {
		return true
	}
	hidden := doc.Get("hidden")
	if hidden.IsUndefined() || hidden.IsNull() {
		return true
	}
	return !hidden.Bool()
}

func (o *Operation) listenVisibility() {
	doc := app.Window().Get("document")
	if !doc.Truthy() {
		return
	}
	o.onVisibility = app.FuncOf(func(app.Value, []app.Value) any {
		ctx := o.compoCtx
		ctx.Dispatch(func(app.Context) {
			visible := tabVisible()
			if visible == o.tabVisible {
				return
			}
			o.tabVisible = visible
			if !visible {
				o.stopPlayer()
				o.resetPresence(true)
				return
			}
			if o.shown && o.mounted {
				o.startPlayer()
			}
		})
		return nil
	})
	doc.Call("addEventListener", "visibilitychange", o.onVisibility)
}

func (o *Operation) noVisibility() {
	doc := app.Window().Get("document")
	if doc.Truthy() && o.onVisibility != nil {
		doc.Call("removeEventListener", "visibilitychange", o.onVisibility)
	}
	if o.onVisibility != nil {
		o.onVisibility.Release()
		o.onVisibility = nil
	}
}

// resetPresence drops the live session picture and any queued reports so a
// new stream starts from its own session and snapshot. clearLocal also drops
// the pointer targets, which cannot survive hiding the mode or the tab.
func (o *Operation) resetPresence(clearLocal bool) {
	o.ownSessionID = ""
	o.presenceSessions = make(map[string]apiv0.PresenceSession)
	o.presenceFailed = false
	o.presenceQueue = nil
	o.presenceQueueGen++
	o.presenceSending = false
	o.openedSceneID = uuid.Nil
	o.openedDeployment = 0
	if clearLocal {
		o.localHover = nil
		o.localSelection = nil
	}
}

func (o *Operation) clearPresenceQueue() {
	o.presenceQueue = nil
	o.presenceQueueGen++
	o.presenceSending = false
}

// currentScene resolves the Scene Operation shows, if the Project is deployed.
func (o *Operation) currentScene() (uuid.UUID, bool) {
	if o.player == nil {
		return uuid.Nil, false
	}
	view := o.player.View()
	if !view.Deployed() {
		return uuid.Nil, false
	}
	scene := selectScene(view.Scenes, o.selectedSceneID)
	if scene == uuid.Nil {
		return uuid.Nil, false
	}
	return scene, true
}

// ensureOpenScene reports open_scene when the Session has none yet or the
// selected Scene or Deployment moved. It is called from the Player's change
// callback so the first Deploy of a Project opens its Scene too.
func (o *Operation) ensureOpenScene() {
	if o.ownSessionID == "" || o.author == "" || o.presenceFailed || o.player == nil {
		return
	}
	view := o.player.View()
	if !view.Deployed() {
		return
	}
	scene := selectScene(view.Scenes, o.selectedSceneID)
	if scene == uuid.Nil {
		return
	}
	if view.Deployment.Number != o.openedDeployment {
		o.openedDeployment = view.Deployment.Number
		o.openedSceneID = uuid.Nil
	}
	if o.openedSceneID == scene {
		return
	}
	o.openedSceneID = scene
	o.enqueuePresence(recordv0.ActivityActionOpenScene, scene, nil)
}

// onSceneChanged handles a tab switch: the local hover and selection belong
// to the old Scene, so they are dropped and open_scene is reported for the
// new one (which clears them on the server too).
func (o *Operation) onSceneChanged() {
	o.localHover = nil
	o.localSelection = nil
	o.openedSceneID = uuid.Nil
	o.ensureOpenScene()
	o.compoCtx.Update()
}

// onScenePresence receives the raw transitions of the iframe bridge or the
// Scene canvas. It reports only the transitions; the server decides what is
// highlighted and broadcasts it back to every session, this one included.
func (o *Operation) onScenePresence(action string, widgetID *uuid.UUID) {
	if o.ownSessionID == "" || o.author == "" || o.presenceFailed {
		return
	}
	scene, ok := o.currentScene()
	if !ok {
		return
	}
	target := presenceTarget{sceneID: scene, widgetID: cloneUUID(widgetID)}
	switch action {
	case "hover_enter":
		if o.localHover != nil && o.localHover.equal(target) {
			return
		}
		o.localHover = &target
		o.enqueuePresence(recordv0.ActivityActionHoverEnter, scene, target.widgetID)
	case "hover_leave":
		if o.localHover == nil || !o.localHover.equal(target) {
			return
		}
		o.localHover = nil
		o.enqueuePresence(recordv0.ActivityActionHoverLeave, scene, target.widgetID)
	case "select":
		if widgetID == nil {
			return
		}
		if o.localSelection != nil && o.localSelection.equal(target) {
			o.localSelection = nil
			o.enqueuePresence(recordv0.ActivityActionDeselect, scene, target.widgetID)
			return
		}
		o.localSelection = &target
		o.enqueuePresence(recordv0.ActivityActionSelect, scene, target.widgetID)
	}
}

func (o *Operation) enqueuePresence(action recordv0.ActivityAction, sceneID uuid.UUID, widgetID *uuid.UUID) {
	if o.ownSessionID == "" || o.author == "" || o.presenceFailed {
		return
	}
	o.presenceQueue = append(o.presenceQueue, presenceReport{
		action: action, sceneID: sceneID, widgetID: cloneUUID(widgetID),
	})
	o.sendNextPresence()
}

func (o *Operation) sendNextPresence() {
	if o.presenceSending || len(o.presenceQueue) == 0 || o.ownSessionID == "" || o.author == "" || o.content == nil || o.presenceFailed || !o.mounted {
		return
	}
	report := o.presenceQueue[0]
	sessionID := o.ownSessionID
	author := o.author
	project := o.content
	gen := o.presenceQueueGen
	o.presenceSending = true
	uiutil.Do(o.compoCtx, func(c context.Context) (struct{}, error) {
		_, _, err := project.ReportActivity(c, sessionID, author, report.action, report.sceneID, report.widgetID)
		return struct{}{}, err
	}, func(ctx app.Context, _ struct{}, err error) {
		if gen != o.presenceQueueGen || sessionID != o.ownSessionID {
			return
		}
		o.presenceSending = false
		if err != nil {
			o.presenceQueue = nil
			o.presenceQueueGen++
			o.handlePresenceError(ctx, err)
			return
		}
		if len(o.presenceQueue) > 0 {
			o.presenceQueue = o.presenceQueue[1:]
		}
		o.sendNextPresence()
	})
}

// handlePresenceError keeps Operation running when Presence fails: a stale
// target or expired session triggers a resync (a fresh stream and snapshot);
// any other failure hides Presence while the Journal stream keeps Tag values.
func (o *Operation) handlePresenceError(ctx app.Context, err error) {
	switch {
	case errors.Is(err, apiclient.ErrConflict):
		if o.player != nil {
			o.resetPresence(false)
			o.player.Resync()
		}
	case errors.Is(err, apiclient.ErrNotFound):
		// The Player's reads report a gone Project; nothing more here.
	default:
		o.presenceFailed = true
		o.presenceSessions = make(map[string]apiv0.PresenceSession)
		o.clearPresenceQueue()
		o.compoCtx.Update()
	}
	_ = ctx
}

// reportCurrentSceneAndLocal reports open_scene for the current Scene and then
// the current local hover and selection, after a reset or a new session.
func (o *Operation) reportCurrentSceneAndLocal() {
	if o.ownSessionID == "" || o.author == "" || o.presenceFailed || o.player == nil {
		return
	}
	view := o.player.View()
	if !view.Deployed() {
		return
	}
	scene := selectScene(view.Scenes, o.selectedSceneID)
	if scene == uuid.Nil {
		return
	}
	o.openedDeployment = view.Deployment.Number
	o.openedSceneID = scene
	o.enqueuePresence(recordv0.ActivityActionOpenScene, scene, nil)
	if o.localHover != nil && o.localHover.sceneID == scene {
		o.enqueuePresence(recordv0.ActivityActionHoverEnter, scene, o.localHover.widgetID)
	}
	if o.localSelection != nil && o.localSelection.sceneID == scene && o.localSelection.widgetID != nil {
		o.enqueuePresence(recordv0.ActivityActionSelect, scene, o.localSelection.widgetID)
	}
}

// onPresenceEvent handles one named presence event of the live stream.
func (o *Operation) onPresenceEvent(ev apiclient.PresenceEvent) {
	switch ev.Kind {
	case apiv0.PresenceEventSession:
		o.ownSessionID = ev.SessionID
		o.presenceFailed = false
		o.openedSceneID = uuid.Nil
		o.openedDeployment = 0
		o.clearPresenceQueue()
		o.reportCurrentSceneAndLocal()
	case apiv0.PresenceEventSnapshot:
		sessions := make(map[string]apiv0.PresenceSession, len(ev.Sessions))
		for _, session := range ev.Sessions {
			sessions[session.SessionID] = session
		}
		o.presenceSessions = sessions
		o.compoCtx.Update()
	case apiv0.PresenceEventActivity:
		if ev.Activity != nil {
			o.applyLiveActivity(ev.SessionID, *ev.Activity)
			o.compoCtx.Update()
		}
	case apiv0.PresenceEventReset:
		o.presenceSessions = make(map[string]apiv0.PresenceSession)
		o.openedSceneID = uuid.Nil
		o.openedDeployment = 0
		o.clearPresenceQueue()
		o.reportCurrentSceneAndLocal()
		o.compoCtx.Update()
	case apiv0.PresenceEventSessionEnd:
		delete(o.presenceSessions, ev.SessionID)
		o.compoCtx.Update()
	}
}

func (o *Operation) applyLiveActivity(sessionID string, activity recordv0.Activity) {
	session, ok := o.presenceSessions[sessionID]
	if !ok {
		session = apiv0.PresenceSession{SessionID: sessionID}
	}
	session.Author = activity.Actor
	matchTarget := func(target *apiv0.PresenceTarget) bool {
		return target != nil && sameWidget(target.WidgetID, activity.WidgetID)
	}
	switch activity.Action {
	case recordv0.ActivityActionOpenScene:
		session.SceneID = activity.SceneID
		session.Hover = nil
		session.Selection = nil
	case recordv0.ActivityActionHoverEnter:
		session.SceneID = activity.SceneID
		session.Hover = &apiv0.PresenceTarget{WidgetID: cloneUUID(activity.WidgetID)}
	case recordv0.ActivityActionHoverLeave:
		if session.SceneID == activity.SceneID && matchTarget(session.Hover) {
			session.Hover = nil
		}
	case recordv0.ActivityActionSelect:
		session.SceneID = activity.SceneID
		session.Selection = &apiv0.PresenceTarget{WidgetID: cloneUUID(activity.WidgetID)}
	case recordv0.ActivityActionDeselect:
		if session.SceneID == activity.SceneID && matchTarget(session.Selection) {
			session.Selection = nil
		}
	}
	o.presenceSessions[sessionID] = session
}

// scenePresenceAuthors lists the authors whose session opened each Scene,
// collapsed per author for the tab badge.
func (o *Operation) scenePresenceAuthors(sceneID uuid.UUID) []uiutil.PresenceAuthor {
	var names []string
	for _, session := range o.presenceSessions {
		if session.SceneID == sceneID {
			names = append(names, session.Author)
		}
	}
	return uiutil.PresenceAuthors(names)
}

// overlaysFor builds the highlight picture of one Scene from the live
// sessions: who hovers or selects each Widget and who hovers the Scene itself.
func (o *Operation) overlaysFor(sceneID uuid.UUID) (map[uuid.UUID]livescene.Highlight, []uiutil.PresenceAuthor) {
	hoverNames := make(map[uuid.UUID][]string)
	selectionNames := make(map[uuid.UUID][]string)
	var sceneHoverNames []string
	for _, session := range o.presenceSessions {
		if session.SceneID != sceneID {
			continue
		}
		if session.Hover != nil {
			if session.Hover.WidgetID != nil {
				hoverNames[*session.Hover.WidgetID] = append(hoverNames[*session.Hover.WidgetID], session.Author)
			} else {
				sceneHoverNames = append(sceneHoverNames, session.Author)
			}
		}
		if session.Selection != nil && session.Selection.WidgetID != nil {
			selectionNames[*session.Selection.WidgetID] = append(selectionNames[*session.Selection.WidgetID], session.Author)
		}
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
