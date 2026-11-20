package project

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/draglist"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// ── The order of the Scenes (task 101) ───────────────────────────────────────
//
// The Scenes are content: the server lists them in creation order, and a Scene
// is created, renamed and deleted like any other part of the Draft. The order
// the person arranges them in is their own view of that list, a per-user
// setting keyed by the Project, as the order of a Library's WidgetTypes is
// (task 99, ADR 0024): it states no Draft Version, records no DraftChange and
// rides no outbox row. A Scene the order does not name follows the placed ones
// in the server's order, and an ID of a Scene deleted elsewhere is ignored.
const (
	// sceneDragPrefix and sceneDragRoot name the list for the browser's drag
	// and for ui/draglist's pointer gesture: the root of the list carries
	// data-scene="scenes", its rows data-scene-row and their handles
	// data-scene-grip.
	sceneDragPrefix = "scene"
	sceneDragRoot   = "scenes"
)

// sortableScenes reports whether the rows can be dragged: the person's order is
// a setting this server has, and a Project is shown to arrange.
func (p *Project) sortableScenes() bool {
	return !p.sceneOrderUnavailable && p.projectID != uuid.Nil && p.content != nil
}

// shownScenes returns the Scenes as the list shows them: the IDs the person
// placed first, in that order, then the rest in the server's order — a Scene
// created since the order was written goes last. A placed ID the list does not
// have is ignored, since the order is a view of the content, never an
// invariant about it (ADR 0024).
func (p *Project) shownScenes() []apiv0.SceneResponse {
	shown := make([]apiv0.SceneResponse, 0, len(p.scenes))
	placed := make(map[uuid.UUID]struct{}, len(p.sceneOrder.IDs))
	byID := make(map[uuid.UUID]apiv0.SceneResponse, len(p.scenes))
	for _, sc := range p.scenes {
		byID[sc.ID] = sc
	}
	for _, id := range p.sceneOrder.IDs {
		sc, ok := byID[id]
		if !ok {
			continue
		}
		if _, twice := placed[id]; twice {
			continue
		}
		placed[id] = struct{}{}
		shown = append(shown, sc)
	}
	for _, sc := range p.scenes {
		if _, ok := placed[sc.ID]; !ok {
			shown = append(shown, sc)
		}
	}
	return shown
}

// loadSceneOrder (re)reads the person's arrangement of the shown Project's
// Scenes. A response of a read a newer one overtook is dropped, and a server
// without the setting (an API older than 0.46) leaves the list in the server's
// order with no drag, rather than failing a write on every drop.
func (p *Project) loadSceneOrder(ctx app.Context) {
	if p.projectID == uuid.Nil {
		p.sceneOrder = draglist.Order{}
		return
	}
	projectID := p.projectID
	p.sceneOrderSeq++
	seq := p.sceneOrderSeq
	uiutil.Call(p.compoCtx, func(c context.Context) (apiv0.SceneOrderResponse, error) {
		return p.client.SceneOrder(c, projectID)
	}, func(ctx app.Context, order apiv0.SceneOrderResponse) {
		if seq != p.sceneOrderSeq || p.savingSceneOrder || projectID != p.projectID {
			return
		}
		p.sceneOrder = draglist.Order{IDs: order.SceneIDs, Version: order.Version}
		p.sceneOrderUnavailable = false
		ctx.Update()
	}, func(ctx app.Context, err error) {
		// The failure of the project left is not this one's: its 404 would take
		// the handles of the list shown away.
		if seq != p.sceneOrderSeq || projectID != p.projectID {
			return
		}
		if errors.Is(err, apiclient.ErrNotFound) {
			p.sceneOrderUnavailable = true
			ctx.Update()
			return
		}
		uiutil.ShowError(ctx, err)
	})
}

// moveScene puts the Scene at position from at position to and stores the whole
// order at once, optimistically: a refused write puts the previous arrangement
// back and shows the refusal (task 101).
func (p *Project) moveScene(ctx app.Context, from, to int) {
	if !p.sortableScenes() || p.savingSceneOrder {
		return
	}
	shown := p.shownScenes()
	ids := make([]uuid.UUID, len(shown))
	for i, sc := range shown {
		ids[i] = sc.ID
	}
	moved := draglist.Moved(ids, from, to)
	if moved == nil {
		return
	}
	previous := p.sceneOrder
	p.sceneOrder = draglist.Order{IDs: moved, Version: previous.Version}
	// An order read started before the drop states the arrangement before it:
	// this bump makes its response stale, so it cannot undo the drop on screen
	// and leave the next write stating an older Version.
	p.sceneOrderSeq++
	p.savingSceneOrder = true
	projectID := p.projectID
	ctx.Update()
	uiutil.Do(p.compoCtx, func(c context.Context) (int, error) {
		saved, err := p.client.SetSceneOrder(c, projectID, previous.Version, moved)
		return saved.Version, err
	}, func(ctx app.Context, version int, err error) {
		if projectID != p.projectID {
			// The answer of the project left is not this one's: the switch reset
			// the order it would state the Version of.
			return
		}
		p.savingSceneOrder = false
		if err != nil {
			p.sceneOrder = previous
			uiutil.ShowError(ctx, err)
			// A refused write leaves the arrangement the page read, and a lost
			// response may hide one that landed: the stored order is read again
			// either way.
			p.loadSceneOrder(ctx)
			ctx.Update()
			return
		}
		p.sceneOrder.Version = version
		// The stored arrangement is read again: a read served while this write
		// was in flight could state the arrangement before it.
		p.loadSceneOrder(ctx)
		ctx.Update()
	})
}

// installSceneTouch installs the pointer drag of the rows on a phone: a
// browser's own drag never starts from a touch, and go-app exposes no touch
// events. A build without a browser installs nothing. The gesture finds the
// list on every touch, so one installation serves every Project.
func (p *Project) installSceneTouch() {
	p.uninstallSceneTouch()
	p.releaseSceneTouch = draglist.InstallPointer(sceneDragPrefix, sceneDragRoot, func(from, to int) {
		p.compoCtx.Dispatch(func(ctx app.Context) { p.moveScene(ctx, from, to) })
	})
}

// uninstallSceneTouch drops the listeners of the phone's drag.
func (p *Project) uninstallSceneTouch() {
	if p.releaseSceneTouch == nil {
		return
	}
	p.releaseSceneTouch()
	p.releaseSceneTouch = nil
}

// ── The keyboard of the list ─────────────────────────────────────────────────

// stepSceneSelection moves the selection through the shown list, clamped at its
// ends, and opens the Scene it lands on (task 101).
func (p *Project) stepSceneSelection(ctx app.Context, delta int) {
	shown := p.shownScenes()
	if len(shown) == 0 {
		return
	}
	index := uiutil.IdxByID(shown, p.selectedSceneID, uiutil.SceneID)
	next := index + delta
	switch {
	case index < 0:
		next = 0
	case next < 0:
		next = 0
	case next >= len(shown):
		next = len(shown) - 1
	}
	p.selectScene(ctx, shown[next].ID)
}

// moveSelectedScene moves the selected Scene one place, for Alt+Arrow.
func (p *Project) moveSelectedScene(ctx app.Context, delta int) {
	shown := p.shownScenes()
	index := uiutil.IdxByID(shown, p.selectedSceneID, uiutil.SceneID)
	if index < 0 {
		return
	}
	p.moveScene(ctx, index, index+delta)
}

// onScenesKey is the keyboard of the list: the arrows step the selection, Alt
// with an arrow moves the selected Scene, Enter opens it.
func (p *Project) onScenesKey(ctx app.Context, e app.Event) {
	alt := e.Get("altKey").Bool()
	switch e.Get("key").String() {
	case "ArrowDown":
		e.PreventDefault()
		if alt {
			p.moveSelectedScene(ctx, 1)
			return
		}
		p.stepSceneSelection(ctx, 1)
	case "ArrowUp":
		e.PreventDefault()
		if alt {
			p.moveSelectedScene(ctx, -1)
			return
		}
		p.stepSceneSelection(ctx, -1)
	case "Enter":
		if p.selectedSceneID != uuid.Nil {
			p.selectScene(ctx, p.selectedSceneID)
		}
	}
}
