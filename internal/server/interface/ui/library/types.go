package library

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/draglist"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// ── The list of WidgetTypes (task 93) ─────────────────────────────────────────
//
// The list is the left column of the library's editor: a page of rows, one per
// WidgetType of the selected library's Draft, in the person's own order
// (ADR 0024). The selected row is the type shown in the workspace beside it —
// a click, an arrow key and a created type all open it there (task 101).
// Creating a type sends the request at once and opens the type with its name
// field in editing, so the list holds no draft row and no form.

// contentName is what the mode's content is called in the navigation line
// (task 93): the root of the trail above the library.
const contentName = "Widget types"

// emptyDescription is the quiet text of a type (or a field) without a
// description (task 94).
const emptyDescription = "No description"

// rowsID and rowID name the list and its rows for the browser: the list owns
// the keyboard, and a drag reads the row under the pointer.
func (l *Library) rowsID() string { return "widget-types-rows-" + l.libraryID.String() }

func (l *Library) rowID(id uuid.UUID) string { return "widget-type-row-" + id.String() }

// shownTypes returns the WidgetTypes as the list shows them: the IDs the person
// placed first, in that order, then the rest by name (task 99, ADR 0024). The
// client is what merges: a type the stored order does not name goes after the
// placed ones, and an ID the list does not have is ignored.
func (l *Library) shownTypes() []apiv0.WidgetTypeResponse {
	shown := make([]apiv0.WidgetTypeResponse, 0, len(l.widgetTypes))
	placed := make(map[uuid.UUID]struct{}, len(l.typeOrder.IDs))
	byID := make(map[uuid.UUID]apiv0.WidgetTypeResponse, len(l.widgetTypes))
	for _, it := range l.widgetTypes {
		byID[it.ID] = it
	}
	for _, id := range l.typeOrder.IDs {
		it, ok := byID[id]
		if !ok {
			continue
		}
		if _, twice := placed[id]; twice {
			continue
		}
		placed[id] = struct{}{}
		shown = append(shown, it)
	}
	rest := make([]apiv0.WidgetTypeResponse, 0, len(l.widgetTypes)-len(shown))
	for _, it := range l.widgetTypes {
		if _, ok := placed[it.ID]; !ok {
			rest = append(rest, it)
		}
	}
	slices.SortFunc(rest, func(a, b apiv0.WidgetTypeResponse) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return append(shown, rest...)
}

// typeShown reports whether the workspace beside the list shows a type: the
// list holds the selected one (task 101).
func (l *Library) typeShown() bool {
	_, ok := l.findItem(l.selectedID)
	return ok
}

// openType shows the WidgetType id in the workspace beside the list: a row's
// click or Enter, a created type (task 93) and the way back from a screen landed
// on. A type always opens on its details, whatever screen was left open before
// (task 95).
func (l *Library) openType(ctx app.Context, id uuid.UUID) {
	if _, ok := l.findItem(id); !ok {
		return
	}
	l.selectItem(id)
	l.screen = screenDetails
	l.resetTypeEdits()
	uiutil.StoreID(ctx, selectedIDKey, id)
	l.onScreen()
	if l.mounted {
		l.compoCtx.Update()
	}
}

// closeType empties the workspace and leaves the list unselected: the panel's
// arrow, the trail's step and the Open of the page all land here (task 93,
// task 101). The screen it was on is forgotten with its drafts (task 95).
func (l *Library) closeType() {
	if l.selectedID == uuid.Nil {
		return
	}
	l.clearSelection()
	uiutil.StoreID(l.compoCtx, selectedIDKey, uuid.Nil)
	l.onScreen()
	if l.mounted {
		l.compoCtx.Update()
	}
}

// selectType opens the WidgetType id in the workspace, as the arrow keys step
// through the rows (task 93, task 101): a step shows the type it lands on.
func (l *Library) selectType(ctx app.Context, id uuid.UUID) {
	if id == l.selectedID {
		return
	}
	if _, ok := l.findItem(id); !ok {
		return
	}
	l.selectItem(id)
	l.screen = screenDetails
	uiutil.StoreID(ctx, selectedIDKey, id)
	l.onScreen()
	ctx.Update()
}

// clickType is a click on a row: it opens the type in the workspace, and a
// click on the type already open puts it back on its details (task 93,
// task 101).
func (l *Library) clickType(ctx app.Context, id uuid.UUID) {
	if id == l.selectedID && l.screen == screenDetails {
		return
	}
	l.openType(ctx, id)
}

// stepTypeSelection moves the selection through the shown list, clamped at its
// ends (task 93).
func (l *Library) stepTypeSelection(ctx app.Context, delta int) {
	shown := l.shownTypes()
	if len(shown) == 0 {
		return
	}
	index := uiutil.IdxByID(shown, l.selectedID, uiutil.WidgetTypeID)
	next := index + delta
	switch {
	case index < 0:
		next = 0
	case next < 0:
		next = 0
	case next >= len(shown):
		next = len(shown) - 1
	}
	l.selectType(ctx, shown[next].ID)
}

// moveSelectedType moves the selected type one place, for Alt+Arrow (task 93).
func (l *Library) moveSelectedType(ctx app.Context, delta int) {
	shown := l.shownTypes()
	index := uiutil.IdxByID(shown, l.selectedID, uiutil.WidgetTypeID)
	if index < 0 {
		return
	}
	l.moveType(ctx, index, index+delta)
}

// onTypesKey is the keyboard of the list: the arrows step the selection, Alt
// with an arrow moves the selected type, Enter opens it (task 93).
func (l *Library) onTypesKey(ctx app.Context, e app.Event) {
	alt := e.Get("altKey").Bool()
	switch e.Get("key").String() {
	case "ArrowDown":
		e.PreventDefault()
		if alt {
			l.moveSelectedType(ctx, 1)
			return
		}
		l.stepTypeSelection(ctx, 1)
	case "ArrowUp":
		e.PreventDefault()
		if alt {
			l.moveSelectedType(ctx, -1)
			return
		}
		l.stepTypeSelection(ctx, -1)
	case "Enter":
		if l.selectedID != uuid.Nil {
			l.openType(ctx, l.selectedID)
		}
	}
}

// ── The order of the list (task 99) ──────────────────────────────────────────

// loadTypeOrder (re)reads the person's order of the selected library's
// WidgetTypes. A response of a read a newer one overtook is dropped, and a
// server without the setting (an API older than 0.45) leaves the list by name
// with no drag, rather than failing a write on every load.
func (l *Library) loadTypeOrder(ctx app.Context) {
	if l.libraryID == uuid.Nil {
		l.typeOrder = draglist.Order{}
		return
	}
	libraryID := l.libraryID
	l.typeOrderSeq++
	seq := l.typeOrderSeq
	uiutil.Call(l.compoCtx, func(c context.Context) (apiv0.WidgetTypeOrderResponse, error) {
		return l.client.WidgetTypeOrder(c, libraryID)
	}, func(ctx app.Context, order apiv0.WidgetTypeOrderResponse) {
		if seq != l.typeOrderSeq || l.savingTypeOrder || libraryID != l.libraryID {
			return
		}
		l.typeOrder = draglist.Order{IDs: order.WidgetTypeIDs, Version: order.Version}
		ctx.Update()
	}, func(ctx app.Context, err error) {
		// The failure of the library left is not this one's: its 404 would take
		// the handles of the list shown away (task 73).
		if seq != l.typeOrderSeq || libraryID != l.libraryID {
			return
		}
		if errors.Is(err, apiclient.ErrNotFound) {
			l.typeOrderUnavailable = true
			ctx.Update()
			return
		}
		uiutil.ShowError(ctx, err)
	})
}

// moveType puts the type at position from at position to and stores the whole
// order at once, optimistically: a refused write puts the previous
// arrangement back and shows the refusal (task 99).
func (l *Library) moveType(ctx app.Context, from, to int) {
	if l.libraryID == uuid.Nil || l.typeOrderUnavailable || l.savingTypeOrder {
		return
	}
	shown := l.shownTypes()
	ids := make([]uuid.UUID, len(shown))
	for i, it := range shown {
		ids[i] = it.ID
	}
	moved := draglist.Moved(ids, from, to)
	if moved == nil {
		return
	}
	previous := l.typeOrder
	l.typeOrder = draglist.Order{IDs: moved, Version: previous.Version}
	// An order read started before the drop states the arrangement before it:
	// this bump makes its response stale, so it cannot undo the drop on screen
	// and leave the next write stating an older Version.
	l.typeOrderSeq++
	l.savingTypeOrder = true
	libraryID := l.libraryID
	ctx.Update()
	uiutil.Do(l.compoCtx, func(c context.Context) (int, error) {
		saved, err := l.client.SetWidgetTypeOrder(c, libraryID, previous.Version, moved)
		return saved.Version, err
	}, func(ctx app.Context, version int, err error) {
		if libraryID != l.libraryID {
			// The answer of the library left is not this one's: the switch reset
			// the order it would state the Version of (task 73).
			return
		}
		l.savingTypeOrder = false
		if err != nil {
			l.typeOrder = previous
			uiutil.ShowError(ctx, err)
			// A refused write leaves the arrangement the page read, and a lost
			// response may hide one that landed: the stored order is read again
			// either way (task 99).
			l.loadTypeOrder(ctx)
			ctx.Update()
			return
		}
		l.typeOrder.Version = version
		// The stored arrangement is read again: a read served while this write
		// was in flight could state the arrangement before it.
		l.loadTypeOrder(ctx)
		ctx.Update()
	})
}

// sortableTypes reports whether the rows can be dragged: the person's order is
// a server setting this server has, and a library is shown to arrange.
func (l *Library) sortableTypes() bool {
	return !l.typeOrderUnavailable && l.libraryID != uuid.Nil
}

// installTypeTouch installs the pointer drag of the rows on a phone (task 93):
// a browser's own drag never starts from a touch, and go-app exposes no touch
// events. A build without a browser installs nothing. The gesture finds the
// list on every touch, so one installation serves every library and every
// return from a type to the list.
func (l *Library) installTypeTouch() {
	l.uninstallTypeTouch()
	l.releaseTypeTouch = draglist.InstallPointer("widget-type", typeListID, func(from, to int) {
		l.compoCtx.Dispatch(func(ctx app.Context) { l.moveType(ctx, from, to) })
	})
}

// uninstallTypeTouch drops the listeners of the phone's drag.
func (l *Library) uninstallTypeTouch() {
	if l.releaseTypeTouch == nil {
		return
	}
	l.releaseTypeTouch()
	l.releaseTypeTouch = nil
}
