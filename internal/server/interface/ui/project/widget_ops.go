package project

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/toast"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// ── Widget CRUD ───────────────────────────────────────────────────────────────

// createWidget places a Widget of the WidgetType typeID at (x, y) on the
// selected Scene and selects it.
func (p *Project) createWidget(ctx app.Context, typeID uuid.UUID, x, y float64) {
	if p.waitMoves(ctx, func(ctx app.Context) { p.createWidget(ctx, typeID, x, y) }) {
		return
	}
	sceneID := p.selectedSceneID
	if sceneID == uuid.Nil {
		return
	}
	w := apiv0.WidgetResponse{
		Name:     "Widget",
		Position: apiv0.PositionResponse{X: x, Y: y},
		Size:     apiv0.SizeResponse{Width: 120, Height: 60},
		Origin:   apiv0.OriginResponse{X: 0.5, Y: 0.5},
		TypeID:   typeID,
		SceneID:  sceneID,
	}
	if wt, ok := p.widgetTypeByID(typeID); ok {
		w.Name = wt.Name
		if wt.DefaultWidth > 0 {
			w.Size.Width = wt.DefaultWidth
		}
		if wt.DefaultHeight > 0 {
			w.Size.Height = wt.DefaultHeight
		}
	}
	req := apiv0.CreateWidgetRequest(widgetRequest(w, p.draftVersion()))
	mark := p.markDraft()
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.CreateWidgetResponse, error) {
		return content.CreateWidget(c, sceneID, req)
	}, func(ctx app.Context, created apiv0.CreateWidgetResponse) {
		p.observeDraftVersion(mark, created.Version)
		// The new Widget exists from now: a list requested before it keeps
		// it and the selection (task 61). It is on the canvas at once, as a
		// created Scene is in its list.
		p.draftVersions.Touch(created.ID)
		w.ID = created.ID
		if p.selectedSceneID == sceneID {
			p.widgets = append(p.widgets, w)
		}
		p.selectedWidgetIDs = []uuid.UUID{created.ID}
		uiutil.StoreID(ctx, p.selectionKey(widgetIDKey), created.ID)
		p.syncEditingFields(w)
		p.loadWidgets(ctx)
		p.loadDraftState(ctx)
	}, p.rejectedSceneEdit(nil))
}

// deleteWidget deletes the Widget widgetID of the selected Scene. The
// response states the Draft's new Version; one that does not (a body the
// client could not read) leaves it unknown, so the known one, now stale, is
// forgotten and the Scenes are reread.
// startDeleteWidget opens the modal confirmation of a Widget's removal: a yes
// or no, since a Widget is one element of the Scene and the trash is beside it
// (task 101).
func (p *Project) startDeleteWidget(ctx app.Context, widgetID uuid.UUID) {
	w, ok := p.findWidget(widgetID)
	if !ok {
		return
	}
	p.deletingWidgetID = w.ID
	p.confirm = uiutil.Confirm{
		Open:      true,
		Danger:    true,
		Label:     "Delete",
		Title:     `Delete the widget "` + w.Name + `"?`,
		OnConfirm: p.commitDeleteWidget,
		OnCancel:  p.cancelDeleteWidget,
	}
	ctx.Update()
}

// cancelDeleteWidget closes the confirmation without a request.
func (p *Project) cancelDeleteWidget(ctx app.Context) {
	p.deletingWidgetID = uuid.Nil
	p.confirm = uiutil.Confirm{}
	ctx.Update()
}

// commitDeleteWidget removes the Widget once Delete is pressed: the confirmation
// asks no name, a Widget being one element of the Scene.
func (p *Project) commitDeleteWidget(ctx app.Context) {
	if p.deletingWidgetID == uuid.Nil {
		return
	}
	if _, ok := p.findWidget(p.deletingWidgetID); !ok {
		p.cancelDeleteWidget(ctx)
		return
	}
	widgetID := p.deletingWidgetID
	p.deletingWidgetID = uuid.Nil
	p.confirm = uiutil.Confirm{}
	p.deleteWidget(ctx, widgetID)
}

func (p *Project) deleteWidget(ctx app.Context, widgetID uuid.UUID) {
	if p.waitMoves(ctx, func(ctx app.Context) { p.deleteWidget(ctx, widgetID) }) {
		return
	}
	sceneID := p.selectedSceneID
	mark := p.markDraft()
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.WidgetResponse, error) {
		return content.DeleteWidget(c, sceneID, widgetID, p.draftVersion())
	}, func(ctx app.Context, deleted apiv0.WidgetResponse) {
		if deleted.Version > 0 {
			p.observeDraftVersion(mark, deleted.Version)
		} else {
			p.forgetDraftVersion()
			p.loadScenes(ctx)
		}
		p.loadDraftState(ctx)
		if p.isWidgetSelected(widgetID) {
			p.removeWidgetFromSelection(ctx, widgetID)
		}
		filtered := p.widgets[:0]
		for _, w := range p.widgets {
			if w.ID != widgetID {
				filtered = append(filtered, w)
			}
		}
		p.widgets = filtered
		// The page edited a Widget that is gone: the canvas is back, where the
		// next Widget can be chosen (task 101).
		if p.sceneShown() == sceneWidgetProperties {
			p.sceneScreen = sceneCanvas
			if p.mounted {
				ctx.Update()
			}
		}
	}, p.rejectedSceneEdit(nil))
}

func (p *Project) saveWidgetName(ctx app.Context) {
	if p.waitMoves(ctx, func(ctx app.Context) { p.saveWidgetName(ctx) }) {
		return
	}
	if strings.TrimSpace(p.widgetEdit.name) == "" {
		return
	}
	idx := p.selectedWidgetIdx()
	if idx < 0 {
		return
	}
	p.widgets[idx].Name = p.widgetEdit.name
	p.putWidget(ctx, p.widgets[idx])
}

func (p *Project) saveWidgetGeometry(ctx app.Context) {
	if p.waitMoves(ctx, func(ctx app.Context) { p.saveWidgetGeometry(ctx) }) {
		return
	}
	idx := p.selectedWidgetIdx()
	if idx < 0 {
		return
	}
	current := p.widgets[idx]
	// A field whose text still shows the Widget's value keeps that value
	// exactly: the editor rounds it, and parsing the rounded text would
	// change a field the user never touched (task 61).
	shown := widgetEditFieldsOf(current)
	var nf numberFields
	posX := nf.geometry("position X", p.widgetEdit.posX, shown.posX, current.Position.X)
	posY := nf.geometry("position Y", p.widgetEdit.posY, shown.posY, current.Position.Y)
	posZ := nf.int("position Z", p.widgetEdit.posZ)
	width := nf.int("width", p.widgetEdit.width)
	height := nf.int("height", p.widgetEdit.height)
	originX := nf.geometry("origin X", p.widgetEdit.originX, shown.originX, current.Origin.X)
	originY := nf.geometry("origin Y", p.widgetEdit.originY, shown.originY, current.Origin.Y)
	rotDeg := nf.geometry("rotation", p.widgetEdit.rotation, shown.rotation, current.Rotation.Degrees)
	if nf.err != nil {
		p.compoCtx.NewActionWithValue(toast.ActionAdd, toast.ClientError(nf.err))
		p.syncEditingFields(current)
		return
	}

	p.widgets[idx].Position = apiv0.PositionResponse{X: posX, Y: posY, Z: posZ}
	p.widgets[idx].Size = apiv0.SizeResponse{Width: width, Height: height}
	p.widgets[idx].Origin = apiv0.OriginResponse{X: originX, Y: originY}
	p.widgets[idx].Rotation = apiv0.RotationResponse{Degrees: rotDeg}
	// Show the fields as the widget now holds them, so that the reload after
	// a rejected save puts the server's values back (mergeWidgetEditingFields
	// keeps only fields the user changed since).
	p.syncEditingFields(p.widgets[idx])
	p.putWidget(ctx, p.widgets[idx])
}

func (p *Project) bindPort(ctx app.Context, portName string, tagID uuid.UUID) {
	if p.waitMoves(ctx, func(ctx app.Context) { p.bindPort(ctx, portName, tagID) }) {
		return
	}
	if _, single := p.singleSelected(); !single || portName == "" || tagID == uuid.Nil {
		return
	}
	idx := p.selectedWidgetIdx()
	if idx < 0 {
		return
	}
	found := false
	for i, b := range p.widgets[idx].PortBindings {
		if b.PortName == portName {
			p.widgets[idx].PortBindings[i].TagID = tagID
			found = true
			break
		}
	}
	if !found {
		p.widgets[idx].PortBindings = append(p.widgets[idx].PortBindings, apiv0.PortBinding{
			PortName: portName,
			TagID:    tagID,
		})
	}
	p.putWidget(ctx, p.widgets[idx])
}

func (p *Project) unbindPort(ctx app.Context, portName string) {
	if p.waitMoves(ctx, func(ctx app.Context) { p.unbindPort(ctx, portName) }) {
		return
	}
	idx := p.selectedWidgetIdx()
	if idx < 0 {
		return
	}
	filtered := make([]apiv0.PortBinding, 0, len(p.widgets[idx].PortBindings))
	for _, b := range p.widgets[idx].PortBindings {
		if b.PortName != portName {
			filtered = append(filtered, b)
		}
	}
	p.widgets[idx].PortBindings = filtered
	p.putWidget(ctx, p.widgets[idx])
}

// putWidget saves w on the selected Scene at the Scene's known version.
func (p *Project) putWidget(ctx app.Context, w apiv0.WidgetResponse) {
	if p.waitMoves(ctx, func(ctx app.Context) { p.putWidget(ctx, w) }) {
		return
	}
	sceneID := p.selectedSceneID
	req := apiv0.UpdateWidgetRequest(widgetRequest(w, p.draftVersion()))
	mark := p.markDraft()
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.UpdateWidgetResponse, error) {
		return content.UpdateWidget(c, sceneID, w.ID, req)
	}, func(ctx app.Context, updated apiv0.UpdateWidgetResponse) {
		p.observeDraftVersion(mark, updated.Version)
		p.loadDraftState(ctx)
	}, p.rejectedSceneEdit(p.loadWidgets))
}

// widgetRequest is the body that writes w at sceneVersion; it converts to
// both apiv0.CreateWidgetRequest and apiv0.UpdateWidgetRequest.
func widgetRequest(w apiv0.WidgetResponse, sceneVersion int) apiv0.UpdateWidgetRequest {
	// Copies, never nil: the body is marshalled later, on the Async goroutine,
	// while the UI may already change p.widgets in place (bindPort).
	labels := append([]string{}, w.Labels...)
	bindings := append([]apiv0.PortBinding{}, w.PortBindings...)
	return apiv0.UpdateWidgetRequest{
		Name:         w.Name,
		Position:     apiv0.PositionRequest(w.Position),
		Size:         apiv0.SizeRequest(w.Size),
		Origin:       apiv0.OriginRequest(w.Origin),
		Rotation:     apiv0.RotationRequest(w.Rotation),
		TypeID:       w.TypeID,
		Version:      sceneVersion,
		Labels:       labels,
		PortBindings: bindings,
	}
}

// ── Drag finalisation ─────────────────────────────────────────────────────────

// pressWidget is what a plain (unmodified) press on a Widget does: the
// selection is replaced with an unselected Widget and the selection begins to
// move with it.
func (p *Project) pressWidget(ctx app.Context, e app.Event, id uuid.UUID) {
	if !p.isWidgetSelected(id) {
		p.selectOnly(ctx, id)
	}
	p.beginWidgetDrag(ctx, e, id)
}

// beginWidgetDrag starts moving the selection with the Widget id, recording
// where every selected Widget is now. A pending arrow series is sent first.
func (p *Project) beginWidgetDrag(ctx app.Context, e app.Event, id uuid.UUID) {
	if p.selectedSceneID == uuid.Nil {
		return
	}
	p.endArrowSeries(ctx)
	p.dragSceneID = p.selectedSceneID
	p.dragGroup = slices.Clone(p.selectedWidgetIDs)
	if !slices.Contains(p.dragGroup, id) {
		p.dragGroup = []uuid.UUID{id}
	}
	p.dragStartPositions = p.positionsOf(p.dragGroup)
	p.draggingWidgetID = id
	p.dragStartCliX = e.Get("clientX").Float()
	p.dragStartCliY = e.Get("clientY").Float()
	p.dragLastCliX, p.dragLastCliY = p.dragStartCliX, p.dragStartCliY
	p.dragAltHeld = e.Get("altKey").Bool()
	p.dragGuides = dragGuides{}
	if w, ok := p.findWidget(id); ok {
		p.dragStartGeometry = geometryOf(w)
	}
	p.dragDidMove = false
}

// moveWidgetDrag moves the dragged selection to the pointer: each Widget from
// the position it had when the drag began, by one common delta. Unless Alt is
// held, the selection's bounding box — the one Widget's or the group's common
// one — is snapped to the nearest Widget or Scene target within 6 px on each
// axis, and the guides of the snapped axes are drawn over the Widgets (task
// 41). A free axis keeps the raw delta, so positions stay float64.
func (p *Project) moveWidgetDrag(clientX, clientY float64) {
	p.dragLastCliX, p.dragLastCliY = clientX, clientY
	dx, dy := clientX-p.dragStartCliX, clientY-p.dragStartCliY
	p.dragGuides = dragGuides{}
	if !p.dragAltHeld {
		if start, ok := p.dragStartBounds(); ok {
			width, height := p.sceneSize()
			snapped := snapMove(start, dx, dy, snapTargetsOf(p.widgets, p.dragGroup, width, height))
			dx, dy = snapped.dx, snapped.dy
			p.dragGuides = dragGuides{vertical: snapped.guideX, horizontal: snapped.guideY}
		}
	}
	for _, id := range p.dragGroup {
		start, ok := p.dragStartPositions[id]
		if !ok {
			continue
		}
		i := uiutil.IdxByID(p.widgets, id, uiutil.WidgetID)
		if i < 0 {
			continue
		}
		p.widgets[i].Position.X = start.X + dx
		p.widgets[i].Position.Y = start.Y + dy
	}
	p.syncMovedEditingFields()
}

// dragStartBounds is the common bounding box of the dragged Widgets where the
// drag began, so that a group is snapped as one (task 41).
func (p *Project) dragStartBounds() (bounds, bool) {
	var box bounds
	first := true
	for _, id := range p.dragGroup {
		w, ok := p.findWidget(id)
		if !ok {
			continue
		}
		if start, ok := p.dragStartPositions[id]; ok {
			w.Position = start
		}
		b := widgetBounds(w)
		if first {
			box, first = b, false
			continue
		}
		box = unionBounds(box, b)
	}
	return box, !first
}

// setDragAlt records Alt of a body drag and re-applies the drag at the pointer's
// last place: pressing Alt frees the Widgets and hides the guides at once, and
// releasing it snaps them back, without waiting for the next mousemove (task
// 41).
func (p *Project) setDragAlt(ctx app.Context, alt bool) {
	if p.dragAltHeld == alt {
		return
	}
	p.dragAltHeld = alt
	// Before the pointer moves there is nothing to free or snap: the mousedown
	// alone is a click, and pulling the Widgets then would leave the canvas at
	// a position the mouseup sends no PATCH for.
	if p.draggingWidgetID == uuid.Nil || !p.dragDidMove {
		return
	}
	p.moveWidgetDrag(p.dragLastCliX, p.dragLastCliY)
	if p.mounted {
		ctx.Update()
	}
}

// widgetGeometry is the part of a widget a canvas drag changes.
type widgetGeometry struct {
	Position apiv0.PositionResponse
	Size     apiv0.SizeResponse
	Origin   apiv0.OriginResponse
	Rotation apiv0.RotationResponse
}

func geometryOf(w apiv0.WidgetResponse) widgetGeometry {
	return widgetGeometry{Position: w.Position, Size: w.Size, Origin: w.Origin, Rotation: w.Rotation}
}

// draggedWidgetID returns the widget a canvas drag (move, origin, rotate or
// resize) is changing, or uuid.Nil when none is.
func (p *Project) draggedWidgetID() uuid.UUID {
	for _, id := range []uuid.UUID{p.draggingWidgetID, p.draggingOriginID, p.rotatingWidgetID, p.resizingWidgetID} {
		if id != uuid.Nil {
			return id
		}
	}
	return uuid.Nil
}

// dragChangedWidget reports whether the drag that is ending changed w: a
// click (no move) or a drag back to the start leaves nothing to save, and
// saving it anyway would bump the Draft's Version for every other client.
func (p *Project) dragChangedWidget(w apiv0.WidgetResponse) bool {
	return p.dragDidMove && geometryOf(w) != p.dragStartGeometry
}

func (p *Project) finalizeAllDrags(ctx app.Context) {
	// The guides and Alt go with the body drag, whichever drag ends.
	p.dragGuides, p.dragAltHeld = dragGuides{}, false
	groupDidMove := false
	if p.draggingWidgetID != uuid.Nil {
		id := p.draggingWidgetID
		p.draggingWidgetID = uuid.Nil
		groupDidMove = p.dragDidMove
		if groupDidMove {
			// One PATCH for the whole group, even for a single Widget; a drag
			// that came back to the start sends nothing.
			moves := p.movedFrom(p.dragStartPositions, p.dragGroup)
			p.patchWidgets(ctx, p.dragSceneID, moves)
			p.syncMovedEditingFields()
		} else {
			// A plain click on a selected Widget: now that no drag follows,
			// the selection is that Widget alone.
			p.selectOnly(ctx, id)
		}
		p.dragGroup, p.dragStartPositions, p.dragSceneID = nil, nil, uuid.Nil
	}

	anyDrag := false
	for _, idPtr := range []*uuid.UUID{
		&p.draggingOriginID,
		&p.rotatingWidgetID,
		&p.resizingWidgetID,
	} {
		if *idPtr != uuid.Nil {
			anyDrag = true
			id := *idPtr
			*idPtr = uuid.Nil
			p.saveDraggedWidget(ctx, id)
		}
	}
	if groupDidMove || anyDrag {
		p.dragJustEnded = p.dragDidMove
	}
	p.dragDidMove = false
	if p.widgetsReloadDeferred {
		// The reload the interaction held back is still owed: it waits for a
		// move the drag sent, or runs now when the drag sent none.
		p.widgetsReloadDeferred = false
		if !p.waitMoves(ctx, p.loadWidgets) {
			p.loadWidgets(ctx)
		}
	}
}

func (p *Project) saveDraggedWidget(ctx app.Context, id uuid.UUID) {
	for i := range p.widgets {
		if p.widgets[i].ID == id {
			if !p.dragChangedWidget(p.widgets[i]) {
				break
			}
			if sid, single := p.singleSelected(); single && sid == id {
				p.syncEditingFields(p.widgets[i])
			}
			p.putWidget(ctx, p.widgets[i])
			break
		}
	}
}
