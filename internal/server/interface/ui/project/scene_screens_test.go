package project

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
)

// TestScenePages_OpenOnDetailsAndCloseOneLevelUp: a Scene opens on its details,
// the hub, as a WidgetType does (task 101); the arrow of a page goes to the
// details, the arrow of the details closes the Scene and leaves the list, and
// the navigation line names the Scene and the page.
func TestScenePages_OpenOnDetailsAndCloseOneLevelUp(t *testing.T) {
	url, api := newServer(t)
	sceneID := createScene(t, api, "Kitchen")
	f := mount(t, url, api)
	f.run()

	if f.p.selectedSceneID != sceneID {
		t.Fatalf("the list selected %v, want %v", f.p.selectedSceneID, sceneID)
	}
	if got := f.p.sceneShown(); got != sceneDetails {
		t.Fatalf("the Scene opened on %q, want the details", got)
	}
	html := app.HTMLString(f.p.Render())
	for _, want := range []string{
		`data-screen="scene"`, `data-scene-details-page`, `data-scene-detail-title`,
		`data-scene-detail-size="1"`, `data-scene-detail-widgets="1"`, `data-scene-delete="1"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the details lack %q: %s", want, html)
		}
	}
	if strings.Contains(html, `data-canvas-grid`) {
		t.Errorf("the canvas is drawn under the details: %s", html)
	}
	if got := strings.Count(html, "background:var(--accent-bg)"); got != 1 {
		t.Errorf("the panel lights %d buttons on the details, want the tab alone: %s", got, html)
	}
	if tag := panelButtonTag(html, "Details"); !strings.Contains(tag, "aria-pressed") ||
		!strings.Contains(tag, "var(--accent-bg)") {
		t.Errorf("the Details tab is not the one lit: %q", tag)
	}

	// A page of the Scene takes the details' place; the arrow returns to them.
	f.p.openScenePage(f.p.compoCtx, sceneCanvas)
	f.run()
	if got := f.p.sceneShown(); got != sceneCanvas {
		t.Fatalf("the Canvas tab showed %q", got)
	}
	html = app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-canvas-grid`) || strings.Contains(html, `data-scene-details-page`) {
		t.Errorf("the canvas page does not replace the details: %s", html)
	}
	if !strings.Contains(html, `aria-label="Back to the details"`) {
		t.Errorf("the arrow does not return to the details: %s", html)
	}

	f.p.closeSceneScreen(f.p.compoCtx)
	f.run()
	if got := f.p.sceneShown(); got != sceneDetails {
		t.Errorf("the arrow of the canvas showed %q, want the details", got)
	}
	// The details' arrow closes the Scene and leaves the list.
	f.p.closeSceneScreen(f.p.compoCtx)
	f.run()
	if f.p.selectedSceneID != uuid.Nil || !f.p.sceneClosed {
		t.Errorf("the details' arrow left the Scene %v open", f.p.selectedSceneID)
	}
	html = app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-screen="list"`) || !strings.Contains(html, `data-scene-empty`) {
		t.Errorf("closing the Scene left the list without a note: %s", html)
	}
}

// TestScenePages_TrailNamesTheSceneAndThePage: the navigation line carries the
// Scenes list, the Scene and its page, and every level above the last closes
// one (task 101).
func TestScenePages_TrailNamesTheSceneAndThePage(t *testing.T) {
	url, api := newServer(t)
	sceneID := createScene(t, api, "Kitchen")
	f := mount(t, url, api)
	f.run()

	if got, want := f.p.Trail(), []string{"Scenes", "Kitchen", "Details"}; !slices.Equal(got, want) {
		t.Fatalf("the trail is %v, want %v", got, want)
	}
	f.p.openScenePage(f.p.compoCtx, sceneProperties)
	f.run()
	if got, want := f.p.Trail(), []string{"Scenes", "Kitchen", "Properties"}; !slices.Equal(got, want) {
		t.Errorf("the trail is %v, want %v", got, want)
	}

	f.p.CloseTrailTo(1) // the Scene: back to the details
	f.run()
	if got := f.p.sceneShown(); got != sceneDetails || f.p.selectedSceneID != sceneID {
		t.Errorf("the Scene step left page %q of Scene %v", got, f.p.selectedSceneID)
	}
	f.p.CloseTrailTo(0) // the list: the Scene closes
	f.run()
	if f.p.selectedSceneID != uuid.Nil {
		t.Errorf("the Scenes step left the Scene %v open", f.p.selectedSceneID)
	}
	if got, want := f.p.Trail(), []string{"Scenes"}; !slices.Equal(got, want) {
		t.Errorf("the trail of the list is %v, want %v", got, want)
	}
}

// TestScenePages_DetailsEditsTheName: the name of the Scene is edited on the
// details in place, with the tick and the cross; the Scene properties page has
// no name field to duplicate it (task 101).
func TestScenePages_DetailsEditsTheName(t *testing.T) {
	url, api := newServer(t)
	sceneID := createScene(t, api, "Kitchen")
	f := mount(t, url, api)
	f.run()

	f.p.startDetailName(sceneID)
	f.run()
	if html := app.HTMLString(f.p.Render()); !strings.Contains(html, `data-scene-detail-name="1"`) {
		t.Fatalf("the details have no name field: %s", html)
	}
	f.p.detailNameValue = "Galley"
	f.p.commitDetailName(f.p.compoCtx)
	f.run()
	f.noToasts()
	sc, err := f.api.GetScene(context.Background(), sceneID)
	if err != nil {
		t.Fatalf("read the Scene: %v", err)
	}
	if sc.Name != "Galley" {
		t.Errorf("the Scene is named %q after the edit", sc.Name)
	}
	html := app.HTMLString(f.p.Render())
	if strings.Contains(html, `data-scene-detail-name="1"`) || !strings.Contains(html, "Galley") {
		t.Errorf("the name field did not close onto the new name: %s", html)
	}

	f.p.openScenePage(f.p.compoCtx, sceneProperties)
	f.run()
	html = app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-scene-properties-page`) ||
		!strings.Contains(html, "Background HTML") {
		t.Errorf("the Properties page lacks the Scene's form: %s", html)
	}
	if strings.Contains(html, `data-scene-detail-name`) {
		t.Errorf("the properties page repeats the name field: %s", html)
	}
}

// TestScenePages_WidgetTypesArmThePlacement: a type of the palette hands itself
// to the canvas — no drag can cross two pages —, the canvas says what the next
// click places, and Esc or Cancel drops it (task 101).
func TestScenePages_WidgetTypesArmThePlacement(t *testing.T) {
	f := startProject(t)
	createScene(t, f.api, "Main")
	f.p.loadScenes(f.p.compoCtx)
	f.run()
	libraryID, typeID := libraryWithState(t, f.api)
	if _, err := f.api.ImportLibrary(context.Background(), libraryID,
		apiv0.PutLibraryImportRequest{SavedState: 1}); err != nil {
		t.Fatalf("import: %v", err)
	}
	f.event(apiv0.Event{Type: apiv0.EventLibraryImportCreated, ID: libraryID.String()})
	f.run()
	f.noToasts()

	f.p.openScenePage(f.p.compoCtx, sceneWidgetTypes)
	f.run()
	if html := app.HTMLString(f.p.Render()); !strings.Contains(html, `data-widget-types-page`) ||
		!strings.Contains(html, `data-widget-type-place="1"`) {
		t.Fatalf("the palette has no placement action: %s", html)
	}

	f.p.startPlacingWidget(f.p.compoCtx, typeID)
	f.run()
	if f.p.sceneShown() != sceneCanvas || f.p.placingTypeID != typeID {
		t.Fatalf("the placement left page %q with type %v", f.p.sceneShown(), f.p.placingTypeID)
	}
	html := app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-placing="`+typeID.String()+`"`) ||
		!strings.Contains(html, "click the canvas") ||
		!strings.Contains(html, `data-placing-cancel="1"`) {
		t.Errorf("the canvas does not say what it places: %s", html)
	}

	f.p.cancelPlacing(f.p.compoCtx)
	f.run()
	if f.p.placingTypeID != uuid.Nil {
		t.Errorf("Cancel left type %v armed", f.p.placingTypeID)
	}
	if html := app.HTMLString(f.p.Render()); !strings.Contains(html, `data-placing="none"`) {
		t.Errorf("the notice stays after Cancel: %s", html)
	}
}

// TestPropertiesPage_FollowsTheSelection: one Properties page edits the Widget
// selected on the canvas and shows the Scene's own fields when nothing is
// selected (task 101).
func TestPropertiesPage_FollowsTheSelection(t *testing.T) {
	url, api := newServer(t)
	sceneID := createScene(t, api, "Main")
	typeID := createWidgetType(t, api, "Gauge")
	widgetID := createWidget(t, api, sceneID, typeID, "gauge")
	f := mount(t, url, api)
	f.run()
	f.p.loadWidgets(f.p.compoCtx)
	f.run()

	f.p.clearWidgetSelection(f.p.compoCtx)
	f.p.openScenePage(f.p.compoCtx, sceneProperties)
	f.run()
	html := app.HTMLString(f.p.Render())
	for _, want := range []string{`data-scene-properties-page`, "Background HTML"} {
		if !strings.Contains(html, want) {
			t.Errorf("the page without a selection lacks %q: %s", want, html)
		}
	}
	if strings.Contains(html, `data-widget-danger`) {
		t.Errorf("the page without a selection shows Widget editors: %s", html)
	}

	f.p.selectOnly(f.p.compoCtx, widgetID)
	f.run()
	html = app.HTMLString(f.p.Render())
	for _, want := range []string{`data-scene-properties-page`, "Position (px)", `data-widget-danger="1"`} {
		if !strings.Contains(html, want) {
			t.Errorf("the page of the selected Widget lacks %q: %s", want, html)
		}
	}
	if strings.Contains(html, "Background HTML") {
		t.Errorf("the page of the selected Widget still shows the Scene's fields: %s", html)
	}
}

// TestScenePages_DetailsPreviewTheScene: the details show the whole Scene as
// Operation draws it — the background and every Widget in its place —, not just
// the background, and without the editor's grid, guides or handles (task 101).
func TestScenePages_DetailsPreviewTheScene(t *testing.T) {
	url, api := newServer(t)
	sceneID := createScene(t, api, "Main")
	typeID := createWidgetType(t, api, "Gauge")
	widgetID := createWidget(t, api, sceneID, typeID, "gauge")
	f := mount(t, url, api)
	f.run()
	f.p.loadWidgets(f.p.compoCtx)
	f.run()

	html := app.HTMLString(f.p.renderSceneDetails())
	for _, want := range []string{
		`data-scene-preview="1"`,
		`data-scene-preview-frame="1"`,
		`data-scene-preview-widget="` + widgetID.String() + `"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the preview lacks %q: %s", want, html)
		}
	}
	for _, unwanted := range []string{`data-canvas-grid`, `data-guide`, `data-marquee`} {
		if strings.Contains(html, unwanted) {
			t.Errorf("the preview carries the editor's %q: %s", unwanted, html)
		}
	}
}

// TestScenePages_DesktopKeepsThePanesTogether: a desktop screen shows the
// Canvas with the Widget Types and Properties panes beside it, their tabs open
// and close them, and the Properties pane follows the selection. A phone shows
// one page at a time and no panes (task 101).
func TestScenePages_DesktopKeepsThePanesTogether(t *testing.T) {
	url, api := newServer(t)
	sceneID := createScene(t, api, "Main")
	typeID := createWidgetType(t, api, "Gauge")
	widgetID := createWidget(t, api, sceneID, typeID, "gauge")
	f := mount(t, url, api)
	f.run()
	f.p.loadWidgets(f.p.compoCtx)
	f.run()

	f.p.enterSceneScreen(sceneCanvas)
	f.run()
	html := app.HTMLString(f.p.Render())
	for _, want := range []string{
		`data-canvas-grid`, `data-scene-pane="widget-types"`, `data-scene-pane="properties"`,
		"Background HTML",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the desktop workspace lacks %q: %s", want, html)
		}
	}

	// The Properties pane edits the Widget selected on the canvas.
	f.p.selectOnly(f.p.compoCtx, widgetID)
	f.run()
	html = app.HTMLString(f.p.Render())
	if !strings.Contains(html, "Position (px)") || strings.Contains(html, "Background HTML") {
		t.Errorf("the Properties pane does not follow the selection: %s", html)
	}

	// The Widget Types tab closes its pane and keeps the canvas and the other
	// pane.
	f.p.openSceneTab(f.p.compoCtx, sceneWidgetTypes)
	f.run()
	html = app.HTMLString(f.p.Render())
	if strings.Contains(html, `data-scene-pane="widget-types"`) {
		t.Errorf("the Widget Types pane stays after its tab: %s", html)
	}
	if !strings.Contains(html, `data-scene-pane="properties"`) || !strings.Contains(html, `data-canvas-grid`) {
		t.Errorf("the other panes did not stay: %s", html)
	}

	// A phone shows the page alone.
	f.p.compact = true
	f.p.enterSceneScreen(sceneDetails)
	f.p.enterSceneScreen(sceneCanvas)
	f.run()
	if html := app.HTMLString(f.p.Render()); strings.Contains(html, `data-scene-pane`) {
		t.Errorf("the phone draws the desktop's panes: %s", html)
	}
	f.p.openSceneTab(f.p.compoCtx, sceneProperties)
	f.run()
	if f.p.sceneShown() != sceneProperties {
		t.Errorf("the phone's Properties tab showed %q", f.p.sceneShown())
	}
	if html := app.HTMLString(f.p.Render()); !strings.Contains(html, `data-scene-properties-page`) ||
		strings.Contains(html, `data-canvas-page`) {
		t.Errorf("the phone's Properties page is not alone: %s", html)
	}
}

// TestScenePages_TheScenePagesReplaceTheScenesButton: the panel's Scenes button
// is the way to the list while no Scene is open; once one is open, the four
// pages of that Scene take its place and the button itself is gone (task 105).
func TestScenePages_TheScenePagesReplaceTheScenesButton(t *testing.T) {
	url, api := newServer(t)
	createScene(t, api, "Kitchen")
	f := mount(t, url, api)
	f.run()

	panel := func() string { return app.HTMLString(f.p.renderDeployBar()) }
	html := panel()
	if !strings.Contains(html, "data-scene-tabs") {
		t.Fatalf("the pages of the Scene are not in the panel: %s", html)
	}
	if strings.Contains(html, `aria-label="The scenes of the project"`) {
		t.Errorf("the Scenes button stands beside the pages of the Scene: %s", html)
	}
	for _, label := range []string{"Details", "Canvas", "Widget Types", "Properties"} {
		if tag := panelButtonTag(html, label); tag == "" || strings.Contains(tag, "disabled") {
			t.Errorf("the %s page of the Scene is not offered: %q", label, tag)
		}
	}

	// Back on the list the button takes the pages' place again.
	f.p.closeSceneScreen(f.p.compoCtx)
	f.run()
	if f.p.selectedSceneID != uuid.Nil {
		t.Fatalf("the Scene is still open after its arrow: %v", f.p.selectedSceneID)
	}
	html = panel()
	if strings.Contains(html, "data-scene-tabs") {
		t.Errorf("the pages of the Scene outlived the Scene: %s", html)
	}
	if !strings.Contains(html, `aria-label="The scenes of the project"`) {
		t.Errorf("the Scenes button is gone with no Scene open: %s", html)
	}
}

// TestSceneDeleteConfirmFollowsARenamedScene: a Scene renamed elsewhere while
// the confirmation is open updates the question and the name it asks to type,
// so the deletion stays possible (task 101).
func TestSceneDeleteConfirmFollowsARenamedScene(t *testing.T) {
	url, api := newServer(t)
	sceneID := createScene(t, api, "Kitchen")
	f := mount(t, url, api)
	f.run()

	f.p.confirmDeleteScene(f.p.compoCtx, sceneID, "Kitchen")
	f.run()
	if !f.p.confirm.Open || f.p.confirm.Name != "Kitchen" {
		t.Fatalf("the confirmation: open %v, name %q", f.p.confirm.Open, f.p.confirm.Name)
	}

	sc := f.scene(sceneID)
	if _, err := f.api.UpdateScene(context.Background(), sceneID, apiv0.UpdateSceneRequest{
		Name: "Dining", Width: sc.Width, Height: sc.Height, Version: sc.Version,
	}); err != nil {
		t.Fatalf("rename the scene: %v", err)
	}
	f.p.loadScenes(f.p.compoCtx)
	f.run()

	f.p.renderConfirm()
	if f.p.confirm.Name != "Dining" || !strings.Contains(f.p.confirm.Title, "Dining") {
		t.Fatalf("the confirmation did not follow the rename: %+v", f.p.confirm)
	}
	f.p.confirm.Value = "Dining"
	f.p.commitDeleteScene(f.p.compoCtx)
	f.run()
	f.noToasts()
}
