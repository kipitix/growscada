package project

import (
	"strings"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// ── The pages of a Scene (task 101) ──────────────────────────────────────────
//
// A Scene has four pages: Details, the hub it opens on — its name, its size, a
// preview of the Scene as it is drawn, its Widgets and Delete —; Canvas, the
// working surface; Widget Types, the palette of the types the Project imports;
// and Properties, which edits the Scene's own fields when nothing is selected
// and the Widget selected on the canvas when one is. The tabs of the panel
// switch them, and the navigation line names the Scene and the page
// (`Project · Main · Scenes · Kitchen · Canvas`).
//
// A phone shows one page at a time. A desktop screen keeps the Canvas and may
// show Widget Types and Properties as panes beside it, toggled by their tabs:
// one canvas and two panes, so placing a Widget and editing the Scene or the
// Widget at once never needs a page change.

// scenePage is the page of the selected Scene shown.
type scenePage string

const (
	sceneDetails     scenePage = "details"
	sceneCanvas      scenePage = "canvas"
	sceneWidgetTypes scenePage = "widget-types"
	sceneProperties  scenePage = "properties"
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
		return "Properties"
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

// openSceneTab is the press of a tab of the Scene (task 101). A phone shows one
// page at a time, so the tab opens its page there. A desktop screen keeps the
// Canvas: Details and Canvas open their page, while Widget Types and Properties
// are panes beside the canvas, which their tabs open and close. Coming from the
// details, a pane opens whatever it was before, so the press never hides the
// pane it was asked for.
func (p *Project) openSceneTab(ctx app.Context, page scenePage) {
	if p.selectedSceneID == uuid.Nil {
		return
	}
	if p.screen != screenScenes {
		p.enterScreen(screenScenes)
	}
	if p.compact || page == sceneDetails || page == sceneCanvas {
		p.enterSceneScreen(page)
		if p.mounted {
			ctx.Update()
		}
		return
	}
	fromDetails := p.sceneShown() != sceneCanvas
	if fromDetails {
		if p.sceneShown() == sceneDetails {
			p.cancelDetailName()
		}
		p.sceneScreen = sceneCanvas
		p.onScreen()
	}
	p.setPane(page, fromDetails || !p.paneShown(page))
	p.saveScenePanes(ctx)
	if p.mounted {
		ctx.Update()
	}
}

// openScenePage opens page on the Scenes screen without the toggle of the
// tab: the Scene's details' own button and a page landed on use it.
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

// paneShown reports whether a pane of the canvas is shown on a desktop screen.
func (p *Project) paneShown(page scenePage) bool {
	switch page {
	case sceneWidgetTypes:
		return p.typesShown
	case sceneProperties:
		return p.propertiesShown
	}
	return false
}

// setPane opens or closes one pane of the canvas.
func (p *Project) setPane(page scenePage, shown bool) {
	switch page {
	case sceneWidgetTypes:
		p.typesShown = shown
	case sceneProperties:
		p.propertiesShown = shown
	}
}

// loadScenePanes reads which panes a desktop screen shows: both, until the
// person closes one (task 101).
func (p *Project) loadScenePanes(ctx app.Context) {
	state := "types,properties"
	ctx.LocalStorage().Get(scenePanesKey, &state)
	p.typesShown = strings.Contains(state, "types")
	p.propertiesShown = strings.Contains(state, "properties")
}

// saveScenePanes keeps the panes the person left open, so a reload and another
// Scene show the same workspace.
func (p *Project) saveScenePanes(ctx app.Context) {
	parts := make([]string, 0, 2)
	if p.typesShown {
		parts = append(parts, "types")
	}
	if p.propertiesShown {
		parts = append(parts, "properties")
	}
	ctx.LocalStorage().Set(scenePanesKey, strings.Join(parts, ","))
}

// setCompact records whether the screen is a phone's: one page at a time, with
// the panes of a desktop screen gone. A window that grows keeps the page it
// showed as the pane beside the canvas.
func (p *Project) setCompact(ctx app.Context, compact bool) {
	if p.compact == compact {
		return
	}
	p.compact = compact
	if !compact {
		switch p.sceneShown() {
		case sceneWidgetTypes:
			p.typesShown = true
			p.sceneScreen = sceneCanvas
		case sceneProperties:
			p.propertiesShown = true
			p.sceneScreen = sceneCanvas
		}
	}
	if p.mounted {
		p.onScreen()
		ctx.Update()
	}
}

// watchWidth keeps compact in step with the screen: the tabs of the Scene are
// panes on a desktop screen and pages on a phone.
func (p *Project) watchWidth() {
	if p.onResize != nil {
		return
	}
	p.compact = compactScreen()
	p.onResize = app.FuncOf(func(this app.Value, args []app.Value) any {
		if p.mounted {
			compact := compactScreen()
			p.compoCtx.Dispatch(func(ctx app.Context) { p.setCompact(ctx, compact) })
		}
		return nil
	})
	app.Window().Call("addEventListener", "resize", p.onResize)
}

// noResize releases the listener of watchWidth (OnDismount).
func (p *Project) noResize() {
	if p.onResize == nil {
		return
	}
	app.Window().Call("removeEventListener", "resize", p.onResize)
	p.onResize.Release()
	p.onResize = nil
}

// compactScreen reports whether the screen is a phone's, at the breakpoint the
// styles use (styles.go). A build without a browser is a desktop screen.
func compactScreen() bool {
	w := app.Window()
	if !w.Truthy() {
		return false
	}
	mm := w.Call("matchMedia", "(max-width: 720px)")
	if !mm.Truthy() {
		return false
	}
	return mm.Get("matches").Bool()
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
