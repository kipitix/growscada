package project

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/toast"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// ── Scene CRUD ────────────────────────────────────────────────────────────────

func (p *Project) createScene(ctx app.Context) {
	if p.waitMoves(ctx, func(ctx app.Context) { p.createScene(ctx) }) {
		return
	}
	req := apiv0.CreateSceneRequest{Name: "New Scene", Width: 1920, Height: 1080, Version: p.draftVersion()}
	mark := p.markDraft()
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.CreateSceneResponse, error) {
		return content.CreateScene(c, req)
	}, func(ctx app.Context, created apiv0.CreateSceneResponse) {
		// The new scene is the request as the server stored it: listed and
		// editable at once, before the list is reread. Its ID is known to
		// exist from now, so a list requested before it keeps it (task 61).
		p.observeDraftVersion(mark, created.Version)
		p.draftVersions.Touch(created.ID)
		p.scenes = append(p.scenes, apiv0.SceneResponse{
			ID:             created.ID,
			Name:           req.Name,
			Width:          req.Width,
			Height:         req.Height,
			BackgroundHTML: req.BackgroundHTML,
			Version:        created.Version,
		})
		p.selectedSceneID = created.ID
		p.sceneClosed = false
		p.sceneScreen = sceneDetails
		p.startDetailName(created.ID)
		p.widgets = nil
		uiutil.StoreID(ctx, p.selectionKey(sceneIDKey), created.ID)
		p.clearWidgetSelection(ctx)
		p.syncSceneEditingFields()
		p.loadScenes(ctx)
		p.loadWidgets(ctx)
		p.loadDraftState(ctx)
		p.onScreen()
		if p.mounted {
			ctx.Update()
		}
	}, func(ctx app.Context, err error) { p.rejectedDraftWrite(ctx, err, p.loadScenes) })
}

// confirmDeleteScene reads the scene's widget count and opens its confirmation:
// the question names the scene and warns how much goes with it, and the name is
// typed there, as it is on every page (task 101).
func (p *Project) confirmDeleteScene(ctx app.Context, sceneID uuid.UUID, sceneName string) {
	confirm := func(ctx app.Context, widgetCount int) {
		title := fmt.Sprintf(`Delete the scene "%s"?`, sceneName)
		message := "The scene and everything on it go for good."
		if widgetCount > 0 {
			message = fmt.Sprintf("The scene holds %d widget(s); they go with it.", widgetCount)
		}
		p.deletingSceneID = sceneID
		p.confirm = uiutil.Confirm{
			Open:      true,
			Danger:    true,
			Label:     "Delete",
			Title:     title,
			Message:   message,
			Name:      sceneName,
			OnInput:   func(_ app.Context, value string) { p.confirm.Value = value },
			OnConfirm: p.commitDeleteScene,
			OnCancel:  p.cancelDeleteScene,
		}
		ctx.Update()
	}
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) ([]apiv0.WidgetResponse, error) {
		return content.ListWidgets(c, sceneID)
	}, func(ctx app.Context, widgets []apiv0.WidgetResponse) {
		confirm(ctx, len(widgets))
	}, func(ctx app.Context, err error) {
		confirm(ctx, -1) // unknown
	})
}

// cancelDeleteScene closes the confirmation without a request.
func (p *Project) cancelDeleteScene(ctx app.Context) {
	p.deletingSceneID = uuid.Nil
	p.confirm = uiutil.Confirm{}
	ctx.Update()
}

// commitDeleteScene removes the scene once its name is typed: the server is
// asked only then, and a name that does not match keeps the confirmation open.
func (p *Project) commitDeleteScene(ctx app.Context) {
	if p.deletingSceneID == uuid.Nil {
		return
	}
	sc, ok := p.findScene(p.deletingSceneID)
	if !ok {
		p.cancelDeleteScene(ctx)
		return
	}
	if strings.TrimSpace(p.confirm.Value) != sc.Name {
		p.confirm.Error = "The name does not match"
		ctx.Update()
		return
	}
	sceneID := p.deletingSceneID
	p.deletingSceneID = uuid.Nil
	p.confirm = uiutil.Confirm{}
	p.deleteScene(ctx, sceneID)
}

func (p *Project) deleteScene(ctx app.Context, sceneID uuid.UUID) {
	if p.waitMoves(ctx, func(ctx app.Context) { p.deleteScene(ctx, sceneID) }) {
		return
	}
	mark := p.markDraft()
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.SceneResponse, error) {
		return content.DeleteScene(c, sceneID, p.draftVersion())
	}, func(ctx app.Context, deleted apiv0.SceneResponse) {
		p.observeDraftVersion(mark, deleted.Version)
		p.loadScenes(ctx)
		p.loadDraftState(ctx)
	}, p.rejectedSceneEdit(nil))
}

// selectScene shows the Scene id, as a click on its tab does. The canvas
// selectScene shows the Scene id, as a click on its row does (task 101): it
// opens on its details, the hub of the Scene, whatever page the Scene shown
// before was left on. The canvas forgets the Widgets of the Scene left at once,
// before its own list is read: they are not the ones the user asked for, and
// the empty canvas says the Widgets are on their way (task 61).
func (p *Project) selectScene(ctx app.Context, id uuid.UUID) {
	// A pending arrow series belongs to the Scene being left: it is sent
	// before the shown Widgets change.
	p.endArrowSeries(ctx)
	p.placingTypeID = uuid.Nil
	p.cancelDetailName()
	p.sceneClosed = false
	p.sceneScreen = sceneDetails
	p.selectedSceneID = id
	uiutil.StoreID(ctx, p.selectionKey(sceneIDKey), id)
	p.clearWidgetSelection(ctx)
	p.widgets = nil
	p.syncSceneEditingFields()
	p.loadWidgets(ctx)
	p.onScreen()
	if p.mounted {
		ctx.Update()
	}
}

func (p *Project) saveSceneProperties(ctx app.Context) {
	ctx = p.compoCtx
	if p.waitMoves(ctx, func(ctx app.Context) { p.saveSceneProperties(ctx) }) {
		return
	}
	idx := p.sceneIdx(p.selectedSceneID)
	if idx < 0 {
		return
	}
	var nf numberFields
	w := nf.int("width", p.sceneEdit.width)
	h := nf.int("height", p.sceneEdit.height)
	if nf.err != nil {
		ctx.NewActionWithValue(toast.ActionAdd, toast.ClientError(nf.err))
		p.syncSceneEditingFields()
		return
	}

	sc := &p.scenes[idx]
	sc.Name = p.sceneEdit.name
	sc.Width = w
	sc.Height = h
	sc.BackgroundHTML = p.sceneEdit.background
	// Show the fields as the scene now holds them, so that the reload after
	// a rejected save puts the server's values back (mergeSceneEditingFields
	// keeps only fields the user changed since).
	p.syncSceneEditingFields()
	p.putScene(*sc)
}

func (p *Project) startEditingScene(id uuid.UUID, name string) {
	p.editingSceneID = id
	p.editingSceneName = name
}

func (p *Project) commitSceneEdit(ctx app.Context) {
	if p.waitMoves(ctx, func(ctx app.Context) { p.commitSceneEdit(ctx) }) {
		return
	}
	if p.editingSceneID == uuid.Nil {
		return
	}
	id := p.editingSceneID
	name := p.editingSceneName
	p.editingSceneID = uuid.Nil
	p.editingSceneName = ""

	p.renameScene(ctx, id, name)
}

// renameScene states the Scene's new name: the list, the details and the
// properties form follow it, and the whole Scene is written at the Draft's
// Version. Both name fields — the list's double click and the details' pencil —
// end here (task 101).
func (p *Project) renameScene(ctx app.Context, id uuid.UUID, name string) {
	idx := p.sceneIdx(id)
	if idx < 0 {
		return
	}
	p.scenes[idx].Name = name
	if p.selectedSceneID == id {
		p.sceneEdit.name = name
	}
	p.putScene(p.scenes[idx])
}

// putScene saves the Scene's properties at its known version.
func (p *Project) putScene(sc apiv0.SceneResponse) {
	if p.waitMoves(p.compoCtx, func(ctx app.Context) { p.putScene(sc) }) {
		return
	}
	req := apiv0.UpdateSceneRequest{
		Name:           sc.Name,
		Width:          sc.Width,
		Height:         sc.Height,
		BackgroundHTML: sc.BackgroundHTML,
		Version:        p.draftVersion(),
	}
	mark := p.markDraft()
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.UpdateSceneResponse, error) {
		return content.UpdateScene(c, sc.ID, req)
	}, func(ctx app.Context, updated apiv0.UpdateSceneResponse) {
		// The list holds the properties as saved.
		p.observeDraftVersion(mark, updated.Version)
		p.loadDraftState(ctx)
	}, p.rejectedSceneEdit(p.loadScenes))
}
