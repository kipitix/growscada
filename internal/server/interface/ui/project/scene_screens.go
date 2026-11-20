package project

import (
	"strings"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// ── The pages of a Scene (task 101) ──────────────────────────────────────────
//
// A Scene is edited one page at a time, as a WidgetType is edited one screen at
// a time (ADR 0027). Details is the hub the Scene opens on — its name, its
// size, its background, its Widgets and Delete —, Canvas is the working
// surface, Widget Types is the palette of the types the Project imports, and
// the two Properties pages edit the Scene's own fields and the Widget selected
// on the canvas. The tabs of the panel switch them, the navigation line names
// the Scene and the page (`Project · Main · Scenes · Kitchen · Details`), and a
// phone shows the Scenes list and the page one at a time.

// scenePage is the page of the selected Scene shown.
type scenePage string

const (
	sceneDetails          scenePage = "details"
	sceneCanvas           scenePage = "canvas"
	sceneWidgetTypes      scenePage = "widget-types"
	sceneProperties       scenePage = "scene-properties"
	sceneWidgetProperties scenePage = "widget-properties"
)

// scenePageName is the name of a page in the navigation line and on its tab
// (task 101). Details included, so every page names its place.
func scenePageName(page scenePage) string {
	switch page {
	case sceneDetails:
		return "Details"
	case sceneCanvas:
		return "Canvas"
	case sceneWidgetTypes:
		return "Widget Types"
	case sceneProperties:
		return "Scene properties"
	case sceneWidgetProperties:
		return "Widget properties"
	}
	return ""
}

// sceneShown is the page of the Scene shown; the zero value is Details, the hub
// a Scene opens on.
func (p *Project) sceneShown() scenePage {
	if p.sceneScreen == "" {
		return sceneDetails
	}
	return p.sceneScreen
}

// enterSceneScreen shows page of the Scene selected, dropping what the page
// left held: a placement armed on the canvas, a name being edited on the
// details. The Scene and its page are levels of the navigation line above the
// Scenes (task 101).
func (p *Project) enterSceneScreen(page scenePage) {
	if p.selectedSceneID == uuid.Nil || page == "" || p.sceneShown() == page {
		return
	}
	if p.sceneShown() == sceneCanvas {
		p.placingTypeID = uuid.Nil
	}
	if p.sceneShown() == sceneDetails {
		p.cancelDetailName()
	}
	p.sceneScreen = page
	p.onScreen()
	if p.mounted {
		p.compoCtx.Update()
	}
}

// openScenePage is the press of a tab (task 101): a page of the Scene opens on
// the Scenes screen, whatever screen of the Project was shown.
func (p *Project) openScenePage(ctx app.Context, page scenePage) {
	if p.selectedSceneID == uuid.Nil {
		return
	}
	if p.screen != screenScenes {
		p.enterScreen(screenScenes)
	}
	p.enterSceneScreen(page)
	if p.mounted {
		ctx.Update()
	}
}

// closeSceneScreen is the panel's arrow inside a Scene (task 101): a page goes
// up to the details, and the details go back to the Scenes list.
func (p *Project) closeSceneScreen(ctx app.Context) {
	if p.selectedSceneID == uuid.Nil {
		return
	}
	if p.sceneShown() != sceneDetails {
		p.enterSceneScreen(sceneDetails)
		return
	}
	p.closeScene(ctx)
}

// closeScene empties the workspace: the Scenes stay a list, no Scene is open
// and the tabs of the Scene are off (task 101). It is the arrow of the details,
// the `Scenes` step of the navigation line and the panel's Scenes button when a
// Scene is open.
func (p *Project) closeScene(ctx app.Context) {
	if p.selectedSceneID == uuid.Nil {
		return
	}
	p.endArrowSeries(ctx)
	p.cancelMarquee()
	p.placingTypeID = uuid.Nil
	p.cancelDetailName()
	p.sceneClosed = true
	p.selectedSceneID = uuid.Nil
	uiutil.StoreID(ctx, p.selectionKey(sceneIDKey), uuid.Nil)
	p.clearWidgetSelection(ctx)
	p.widgets = nil
	p.sceneEdit = sceneEditFields{}
	p.sceneScreen = sceneDetails
	p.onScreen()
	if p.mounted {
		ctx.Update()
	}
}

// Trail names the levels above the Project in the navigation line while the
// Scenes are shown (task 101): the Scenes list and, over it, the Scene opened
// and the page of it. The Project's other screens keep their single step, so
// Trail is nil there and Root falls back to ScreenShown.
func (p *Project) Trail() []string {
	if p.screen != screenScenes {
		return nil
	}
	levels := []string{"Scenes"}
	if sc, ok := p.findScene(p.selectedSceneID); ok {
		levels = append(levels, sc.Name, scenePageName(p.sceneShown()))
	}
	return levels
}

// CloseTrailTo closes the levels above level: the Scenes list closes the Scene
// opened, and the Scene closes its page to the details (task 101).
func (p *Project) CloseTrailTo(level int) {
	levels := p.Trail()
	if len(levels) == 0 || level < 0 || level >= len(levels)-1 {
		return
	}
	if level < 1 {
		p.closeScene(p.compoCtx)
		return
	}
	if p.sceneShown() != sceneDetails {
		p.enterSceneScreen(sceneDetails)
	}
}

// ── The name on the details (task 101) ───────────────────────────────────────

// startDetailName opens the name field of the Details page with the name as it
// is now.
func (p *Project) startDetailName(id uuid.UUID) {
	sc, ok := p.findScene(id)
	if !ok {
		return
	}
	p.detailNameEditing, p.detailNameValue = true, sc.Name
}

// cancelDetailName drops the name field of the Details page without a request.
func (p *Project) cancelDetailName() {
	p.detailNameEditing, p.detailNameValue = false, ""
}

// commitDetailName renames the Scene when the field left the server's name; an
// unchanged or an empty one sends nothing, as a name field of a WidgetType does
// (task 101).
func (p *Project) commitDetailName(ctx app.Context) {
	if !p.detailNameEditing {
		return
	}
	id, name := p.selectedSceneID, p.detailNameValue
	p.cancelDetailName()
	sc, ok := p.findScene(id)
	if !ok || name == sc.Name || strings.TrimSpace(name) == "" {
		if p.mounted {
			ctx.Update()
		}
		return
	}
	p.renameScene(ctx, id, name)
}

// ── Placing a Widget (task 101) ──────────────────────────────────────────────

// startPlacingWidget hands the WidgetType typeID to the canvas: the page opens
// and the next click on the canvas places a Widget of the type there. The
// palette is a page of its own now, so a drag from it to the canvas cannot
// happen — and a phone never had one, since a touch never starts a browser
// drag.
func (p *Project) startPlacingWidget(ctx app.Context, typeID uuid.UUID) {
	if p.selectedSceneID == uuid.Nil {
		return
	}
	if _, ok := p.widgetTypeByID(typeID); !ok {
		return
	}
	p.placingTypeID = typeID
	p.enterSceneScreen(sceneCanvas)
	if p.mounted {
		ctx.Update()
	}
}

// cancelPlacing drops the armed placement without creating anything.
func (p *Project) cancelPlacing(ctx app.Context) {
	if p.placingTypeID == uuid.Nil {
		return
	}
	p.placingTypeID = uuid.Nil
	if p.mounted {
		ctx.Update()
	}
}
