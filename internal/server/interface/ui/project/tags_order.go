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

// ── The order of the Tags (task 102) ────────────────────────────────────────
//
// The Tags are content: the server lists them by name, and a Tag is created,
// edited and deleted like any other part of the Draft. The order the person
// arranges them in is their own view of that list, a per-user setting keyed by
// the Project, as the order of the Scenes is (task 101, ADR 0024): it states no
// Draft Version, records no DraftChange and rides no outbox row. A Tag the
// order does not name follows the placed ones in the server's order, and an ID
// of a Tag deleted elsewhere is ignored.
const (
	// tagDragPrefix and tagDragRoot name the list for the browser's drag and
	// for ui/draglist's pointer gesture: the root of the list carries
	// data-tag="tags", its rows data-tag-row and their handles data-tag-grip.
	tagDragPrefix = "tag"
	tagDragRoot   = "tags"
)

// sortableTags reports whether the rows can be dragged: the person's order is
// a setting this server has, and a Project is shown to arrange.
func (p *Project) sortableTags() bool {
	return !p.tagOrderUnavailable && p.projectID != uuid.Nil && p.content != nil
}

// shownTags returns the Tags as the list shows them: the IDs the person placed
// first, in that order, then the rest in the server's order — a Tag created
// since the order was written goes last. A placed ID the list does not have is
// ignored, since the order is a view of the content, never an invariant about
// it (ADR 0024).
func (p *Project) shownTags() []apiv0.TagResponse {
	tags := p.tags.List()
	shown := make([]apiv0.TagResponse, 0, len(tags))
	placed := make(map[uuid.UUID]struct{}, len(p.tagOrder.IDs))
	byID := make(map[uuid.UUID]apiv0.TagResponse, len(tags))
	for _, t := range tags {
		byID[t.ID] = t
	}
	for _, id := range p.tagOrder.IDs {
		t, ok := byID[id]
		if !ok {
			continue
		}
		if _, twice := placed[id]; twice {
			continue
		}
		placed[id] = struct{}{}
		shown = append(shown, t)
	}
	for _, t := range tags {
		if _, ok := placed[t.ID]; !ok {
			shown = append(shown, t)
		}
	}
	return shown
}

// loadTagOrder (re)reads the person's arrangement of the shown Project's Tags.
// A response of a read a newer one overtook is dropped, and a server without
// the setting (an API older than 0.47) leaves the list in the server's order
// with no drag, rather than failing a write on every drop.
func (p *Project) loadTagOrder(ctx app.Context) {
	if p.projectID == uuid.Nil {
		p.tagOrder = draglist.Order{}
		return
	}
	projectID := p.projectID
	p.tagOrderSeq++
	seq := p.tagOrderSeq
	uiutil.Call(p.compoCtx, func(c context.Context) (apiv0.TagOrderResponse, error) {
		return p.client.TagOrder(c, projectID)
	}, func(ctx app.Context, order apiv0.TagOrderResponse) {
		if seq != p.tagOrderSeq || p.savingTagOrder || projectID != p.projectID {
			return
		}
		p.tagOrder = draglist.Order{IDs: order.TagIDs, Version: order.Version}
		p.tagOrderUnavailable = false
		ctx.Update()
	}, func(ctx app.Context, err error) {
		// The failure of the project left is not this one's: its 404 would take
		// the handles of the list shown away.
		if seq != p.tagOrderSeq || projectID != p.projectID {
			return
		}
		if errors.Is(err, apiclient.ErrNotFound) {
			p.tagOrderUnavailable = true
			ctx.Update()
			return
		}
		uiutil.ShowError(ctx, err)
	})
}

// moveTag puts the Tag at position from at position to and stores the whole
// order at once, optimistically: a refused write puts the previous arrangement
// back and shows the refusal (task 102).
func (p *Project) moveTag(ctx app.Context, from, to int) {
	if !p.sortableTags() || p.savingTagOrder {
		return
	}
	shown := p.shownTags()
	ids := make([]uuid.UUID, len(shown))
	for i, t := range shown {
		ids[i] = t.ID
	}
	moved := draglist.Moved(ids, from, to)
	if moved == nil {
		return
	}
	previous := p.tagOrder
	p.tagOrder = draglist.Order{IDs: moved, Version: previous.Version}
	// An order read started before the drop states the arrangement before it:
	// this bump makes its response stale, so it cannot undo the drop on screen
	// and leave the next write stating an older Version.
	p.tagOrderSeq++
	p.savingTagOrder = true
	projectID := p.projectID
	ctx.Update()
	uiutil.Do(p.compoCtx, func(c context.Context) (int, error) {
		saved, err := p.client.SetTagOrder(c, projectID, previous.Version, moved)
		return saved.Version, err
	}, func(ctx app.Context, version int, err error) {
		if projectID != p.projectID {
			// The answer of the project left is not this one's: the switch reset
			// the order it would state the Version of.
			return
		}
		p.savingTagOrder = false
		if err != nil {
			p.tagOrder = previous
			uiutil.ShowError(ctx, err)
			// A refused write leaves the arrangement the page read, and a lost
			// response may hide one that landed: the stored order is read again
			// either way.
			p.loadTagOrder(ctx)
			ctx.Update()
			return
		}
		p.tagOrder.Version = version
		// The stored arrangement is read again: a read served while this write
		// was in flight could state the arrangement before it.
		p.loadTagOrder(ctx)
		ctx.Update()
	})
}

// installTagTouch installs the pointer drag of the rows on a phone: a browser's
// own drag never starts from a touch, and go-app exposes no touch events. A
// build without a browser installs nothing. The gesture finds the list on every
// touch, so one installation serves every Project.
func (p *Project) installTagTouch() {
	p.uninstallTagTouch()
	p.releaseTagTouch = draglist.InstallPointer(tagDragPrefix, tagDragRoot, func(from, to int) {
		p.compoCtx.Dispatch(func(ctx app.Context) { p.moveTag(ctx, from, to) })
	})
}

// uninstallTagTouch drops the listeners of the phone's drag.
func (p *Project) uninstallTagTouch() {
	if p.releaseTagTouch == nil {
		return
	}
	p.releaseTagTouch()
	p.releaseTagTouch = nil
}

// ── The keyboard of the list ─────────────────────────────────────────────────

// stepTagSelection moves the selection through the shown list, clamped at its
// ends, and opens the Tag it lands on (task 102).
func (p *Project) stepTagSelection(ctx app.Context, delta int) {
	shown := p.shownTags()
	if len(shown) == 0 {
		return
	}
	index := uiutil.IdxByID(shown, p.selectedTagID, uiutil.TagID)
	next := index + delta
	switch {
	case index < 0:
		next = 0
	case next < 0:
		next = 0
	case next >= len(shown):
		next = len(shown) - 1
	}
	p.selectTag(ctx, shown[next].ID)
}

// moveSelectedTag moves the selected Tag one place, for Alt+Arrow.
func (p *Project) moveSelectedTag(ctx app.Context, delta int) {
	shown := p.shownTags()
	index := uiutil.IdxByID(shown, p.selectedTagID, uiutil.TagID)
	if index < 0 {
		return
	}
	p.moveTag(ctx, index, index+delta)
}

// onTagsKey is the keyboard of the list: the arrows step the selection, Alt
// with an arrow moves the selected Tag, Enter opens it.
func (p *Project) onTagsKey(ctx app.Context, e app.Event) {
	alt := e.Get("altKey").Bool()
	switch e.Get("key").String() {
	case "ArrowDown":
		e.PreventDefault()
		if alt {
			p.moveSelectedTag(ctx, 1)
			return
		}
		p.stepTagSelection(ctx, 1)
	case "ArrowUp":
		e.PreventDefault()
		if alt {
			p.moveSelectedTag(ctx, -1)
			return
		}
		p.stepTagSelection(ctx, -1)
	case "Enter":
		if p.selectedTagID != uuid.Nil {
			p.selectTag(ctx, p.selectedTagID)
		}
	}
}
