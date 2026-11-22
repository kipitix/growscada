package project

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/servertest"
)

// TestScreens_ImportsAndTagsToggleTheScenes: the panel's Imports and Tags
// buttons open the pages above the scenes and, pressed again, return to them;
// the page shown is lit and the palette is widget types alone (task 98, task
// 101).
func TestScreens_ImportsAndTagsToggleTheScenes(t *testing.T) {
	f := startProject(t)
	f.run()

	html := app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-scenes-list`) {
		t.Fatalf("the scenes show no list: %s", html)
	}
	for _, unwanted := range []string{`data-imports-page`, `data-tags-page`, `data-imports-panel`} {
		if strings.Contains(html, unwanted) {
			t.Errorf("the scenes show %q: %s", unwanted, html)
		}
	}

	f.p.toggleImports(f.p.compoCtx)
	f.run()
	if screen, returnsTo := f.p.ScreenShown(); f.p.screen != screenImports || screen != "Imports" || returnsTo != "the scenes" {
		t.Fatalf("the Imports button: screen %q, shown %q, returning to %q", f.p.screen, screen, returnsTo)
	}
	html = app.HTMLString(f.p.Render())
	for _, want := range []string{
		`data-imports-page`,
		`data-imports-list`,
		"Libraries",
		` aria-pressed`,
		`aria-label="Close the Imports page"`,
		`aria-label="Back to the scenes"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the Imports page does not show %q: %s", want, html)
		}
	}
	if strings.Contains(html, `data-scenes-list`) || strings.Contains(html, `data-scene-workspace`) {
		t.Errorf("the scenes are drawn under the Imports page: %s", html)
	}

	f.p.toggleImports(f.p.compoCtx)
	f.run()
	if screen, returnsTo := f.p.ScreenShown(); f.p.screen != screenScenes || screen != "" || returnsTo != "" {
		t.Errorf("the second press returned to %q, showing %q and returning to %q", f.p.screen, screen, returnsTo)
	}
	if html := app.HTMLString(f.p.Render()); !strings.Contains(html, `data-scenes-list`) {
		t.Errorf("the scenes did not come back: %s", html)
	}

	f.p.toggleTags(f.p.compoCtx)
	f.run()
	if screen, returnsTo := f.p.ScreenShown(); f.p.screen != screenTags || screen != "Tags" || returnsTo != "the scenes" {
		t.Fatalf("the Tags button: screen %q, shown %q, returning to %q", f.p.screen, screen, returnsTo)
	}
	html = app.HTMLString(f.p.Render())
	for _, want := range []string{
		`data-tags-page`, `data-tags-list`, `data-tags-details`,
		"Tags", "Select a tag or create a new one.",
		`aria-label="Close the Tags page"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the Tags page does not show %q: %s", want, html)
		}
	}
	if strings.Contains(html, `data-widget-types-page`) {
		t.Errorf("the palette is drawn under the Tags page: %s", html)
	}

	f.p.toggleTags(f.p.compoCtx)
	f.run()
	if f.p.screen != screenScenes {
		t.Errorf("the second press returned to %q", f.p.screen)
	}
}

// TestScreens_OnePageAtATime: a page's button closes the saved states and the
// saved states close onto the page they were opened from, so one screen is
// shown at a time (task 98).
func TestScreens_OnePageAtATime(t *testing.T) {
	f := startProject(t)
	f.run()

	f.p.toggleImports(f.p.compoCtx)
	f.run()
	f.p.toggleTags(f.p.compoCtx)
	f.run()
	if f.p.screen != screenTags {
		t.Fatalf("the Tags button did not replace the Imports page: %q", f.p.screen)
	}

	// Save from the Tags page: the saved states return to it, not to the
	// scenes.
	f.p.toggleHistory(f.p.compoCtx)
	f.run()
	if f.p.screen != screenSavedStates {
		t.Fatalf("the Save button did not open the saved states: %q", f.p.screen)
	}
	html := app.HTMLString(f.p.Render())
	if !strings.Contains(html, `aria-label="Back to Tags"`) {
		t.Errorf("the saved states do not say where they return: %s", html)
	}
	if strings.Contains(html, `data-tags-page`) {
		t.Errorf("the saved states are drawn under the Tags page: %s", html)
	}
	f.p.closeScreen()
	f.run()
	if f.p.screen != screenTags {
		t.Errorf("the saved states closed onto %q, want the Tags page", f.p.screen)
	}

	// The Tags button leaves the saved states for the Tags page.
	f.p.toggleHistory(f.p.compoCtx)
	f.run()
	f.p.toggleTags(f.p.compoCtx)
	f.run()
	if f.p.screen != screenTags {
		t.Errorf("the Tags button did not close the saved states: %q", f.p.screen)
	}

	// The Imports button leaves an open saved states screen for its page.
	f.p.toggleHistory(f.p.compoCtx)
	f.run()
	f.p.toggleImports(f.p.compoCtx)
	f.run()
	if screen, _ := f.p.ScreenShown(); f.p.screen != screenImports || screen != "Imports" {
		t.Errorf("the Imports button left screen %q, showing %q", f.p.screen, screen)
	}

	// The saved states opened from the Imports page return there.
	f.p.toggleHistory(f.p.compoCtx)
	f.run()
	f.p.closeHistory()
	f.run()
	if f.p.screen != screenImports {
		t.Errorf("the saved states closed onto %q, want the Imports page", f.p.screen)
	}
}

// TestScreens_ThePanelWorksOnThePages: the panel is the same on the pages —
// Ctrl+S opens the saved states from one and closes them back onto it, the
// shortcuts are not refused there —, and the page buttons are off while a Deploy
// or a load of a saved state is in flight, as the right actions are (task 98).
func TestScreens_ThePanelWorksOnThePages(t *testing.T) {
	f := startProject(t)
	f.run()

	f.p.toggleImports(f.p.compoCtx)
	f.run()
	if !f.p.keyActionAllowed() {
		t.Error("the shortcuts are refused on the Imports page")
	}
	f.p.draftUnsaved = true
	f.p.saveFromShortcut(f.p.compoCtx)
	f.run()
	if f.p.screen != screenSavedStates {
		t.Fatalf("Ctrl+S on the Imports page showed %q, want the saved states", f.p.screen)
	}
	f.p.closeScreen()
	f.run()
	if f.p.screen != screenImports {
		t.Errorf("the saved states closed onto %q, want the Imports page", f.p.screen)
	}

	html := app.HTMLString(f.p.Render())
	for _, label := range []string{"Close the Imports page", "The Tags of the project"} {
		if tag := panelButtonTag(html, label); tag == "" || strings.Contains(tag, "disabled") {
			t.Errorf("the %q button is not on while the project is idle: %q", label, tag)
		}
	}

	f.p.loadingSavedState = 1
	html = app.HTMLString(f.p.Render())
	for _, label := range []string{"Close the Imports page", "The Tags of the project"} {
		if tag := panelButtonTag(html, label); tag == "" || !strings.Contains(tag, "disabled") {
			t.Errorf("the %q button is on while a saved state loads: %q", label, tag)
		}
	}
	f.p.loadingSavedState = 0
}

// panelButtonTag is the opening tag of the panel's button whose accessible name
// is label, for the assertions of the panel's states (task 98).
func panelButtonTag(html, label string) string {
	i := strings.Index(html, `aria-label="`+label+`"`)
	if i < 0 {
		return ""
	}
	start := strings.LastIndex(html[:i], "<button")
	if start < 0 {
		return ""
	}
	end := strings.Index(html[i:], ">")
	if end < 0 {
		return ""
	}
	return html[start : i+end]
}

// TestScreens_WidgetTypesPageHasNoImportsPanel: the page of the WidgetTypes is
// the palette alone and the imports live on their page, even when the project
// imports libraries (task 98, task 101).
func TestScreens_WidgetTypesPageHasNoImportsPanel(t *testing.T) {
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
	html := app.HTMLString(f.p.Render())
	for _, unwanted := range []string{`data-imports-page`, `data-import-row`, `data-import-provenance`, "Imported libraries"} {
		if strings.Contains(html, unwanted) {
			t.Errorf("the palette still carries the imports (%q): %s", unwanted, html)
		}
	}
	if !strings.Contains(html, `data-widget-types-page`) ||
		!strings.Contains(html, `data-widget-type-card="`+typeID.String()+`"`) ||
		!hasWidgetType(f.p.widgetTypes, typeID) {
		t.Errorf("the palette lost its widget types: %s", html)
	}
	if !strings.Contains(html, `data-widget-type-place="1"`) {
		t.Errorf("a type cannot be placed on the scene: %s", html)
	}

	f.p.toggleImports(f.p.compoCtx)
	f.run()
	html = app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-import-library-row="`+libraryID.String()+`"`) ||
		!strings.Contains(html, `data-import-dot="`+libraryID.String()+`"`) {
		t.Errorf("the Imports page does not mark the import: %s", html)
	}
}

// TestScreens_TagsPhoneShowsTheListThenTheDetails: the Tags page is one pane at
// a time on a phone — the list, then the properties of the tag chosen or the
// form of a new one —, and the way back returns to the list (task 98).
func TestScreens_TagsPhoneShowsTheListThenTheDetails(t *testing.T) {
	f := startProject(t)
	f.run()
	tagID := createTag(t, f.api, "speed", "integer")
	f.p.loadTags(f.p.compoCtx)
	f.run()

	f.p.toggleTags(f.p.compoCtx)
	f.run()
	html := app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-screen="list"`) {
		t.Errorf("the Tags page opens on %q, want the list", screenOf(html))
	}
	if !strings.Contains(html, `data-tag-row="`+tagID.String()+`"`) {
		t.Errorf("the list does not show the tag: %s", html)
	}
	if strings.Contains(html, `data-tags-back`) {
		t.Errorf("the properties pane draws its own back arrow: %s", html)
	}

	f.p.selectTag(f.p.compoCtx, tagID)
	f.run()
	html = app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-screen="details"`) {
		t.Errorf("choosing a tag leaves the phone on %q, want its properties", screenOf(html))
	}
	for _, want := range []string{"Tag Properties", "speed", "integer"} {
		if !strings.Contains(html, want) {
			t.Errorf("the properties do not show %q: %s", want, html)
		}
	}

	// A phone's way back is the panel's arrow: it closes the details to the
	// list, and only then the page to the scenes.
	f.p.compact = true
	f.p.closeScreen()
	f.run()
	if html := app.HTMLString(f.p.Render()); !strings.Contains(html, `data-screen="list"`) {
		t.Errorf("the panel's arrow left the phone on %q, want the list", screenOf(html))
	}
	if f.p.screen != screenTags {
		t.Errorf("the panel's arrow closed the page %q, want the list of the Tags", f.p.screen)
	}
	f.p.closeScreen()
	f.run()
	if f.p.screen != screenScenes {
		t.Errorf("the second press of the panel's arrow left %q, want the scenes", f.p.screen)
	}

	f.p.toggleTags(f.p.compoCtx)
	f.p.startTagCreation(f.p.compoCtx)
	f.run()
	html = app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-screen="details"`) || !strings.Contains(html, "New Tag") {
		t.Errorf("Create does not open the form on the phone: %s", html)
	}
	f.p.cancelTagCreation()
	f.run()
	if html := app.HTMLString(f.p.Render()); !strings.Contains(html, `data-screen="list"`) {
		t.Errorf("Cancel left the phone on %q", screenOf(html))
	}
}

// TestScreens_OpenShowsTheScenes: the selection page's Open of the project
// already shown returns to the scenes — not to the page or the saved states
// left open — and closes the window a page carried (task 98).
func TestScreens_OpenShowsTheScenes(t *testing.T) {
	f := startProject(t)
	f.run()
	f.p.toggleTags(f.p.compoCtx)
	f.run()
	f.p.toggleHistory(f.p.compoCtx)
	f.run()

	f.p.SetProject(servertest.MainProject)
	f.run()
	if screen, returnsTo := f.p.ScreenShown(); f.p.screen != screenScenes || screen != "" || returnsTo != "" {
		t.Errorf("Open showed screen %q (returning to %q), want the scenes", screen, returnsTo)
	}

	f.p.toggleImports(f.p.compoCtx)
	f.p.selectImportLibrary(f.p.compoCtx, uuid.New())
	f.run()
	f.p.SetProject(servertest.MainProject)
	f.run()
	if f.p.screen != screenScenes {
		t.Errorf("Open left screen %q, want the scenes", f.p.screen)
	}
}

// TestScreens_TheSelectionOutlivesThePage: the tag chosen and the form of a new
// one live while the editor does, so leaving the page for the scenes and
// returning shows them again (task 98).
func TestScreens_TheSelectionOutlivesThePage(t *testing.T) {
	f := startProject(t)
	f.run()
	tagID := createTag(t, f.api, "speed", "integer")
	f.p.loadTags(f.p.compoCtx)
	f.run()

	f.p.toggleTags(f.p.compoCtx)
	f.p.selectTag(f.p.compoCtx, tagID)
	f.run()
	f.p.toggleTags(f.p.compoCtx) // the scenes
	f.run()
	f.p.toggleTags(f.p.compoCtx) // and back
	f.run()
	if f.p.selectedTagID != tagID || f.p.tagsScreen != tagsDetails {
		t.Errorf("selected %v on pane %q, want %v on %q", f.p.selectedTagID, f.p.tagsScreen, tagID, tagsDetails)
	}

	// A change of the project returns to the scenes: the page is not
	// remembered, the way the saved states' screen is not.
	f.p.SetProject(uuid.Nil)
	if f.p.screen != screenScenes || f.p.tagsScreen != tagsList {
		t.Errorf("the project changed into screen %q, pane %q", f.p.screen, f.p.tagsScreen)
	}
}

// screenOf is the data-screen attribute the Tags page states, for the failure
// messages of the phone's panes.
func screenOf(html string) string {
	const marker = `data-screen="`
	i := strings.Index(html, marker)
	if i < 0 {
		return "no data-screen"
	}
	rest := html[i+len(marker):]
	if j := strings.Index(rest, `"`); j >= 0 {
		return rest[:j]
	}
	return rest
}

// TestPanel_OrderAndThePageShown: the panel reads back, the Draft's stack, the
// saved states, then Imports, Scenes and Tags, then the rest; it carries one
// Deployments button, and the page the mode is on — or the saved states — is
// the one lit, as the Library's screen tabs are (task 101).
func TestPanel_OrderAndThePageShown(t *testing.T) {
	f := startProject(t)
	f.p.OnBack = func() {} // Root wires the way back to the selection page
	f.run()

	html := app.HTMLString(f.p.renderDeployBar())
	last := -1
	for _, want := range []string{
		"data-panel-back",
		"data-draft-changes-bar",
		`aria-label="The saved states of the project"`,
		`aria-label="The libraries the project imports"`,
		`aria-label="The scenes of the project"`,
		`aria-label="The Tags of the project"`,
		"data-scene-tabs",
		`aria-label="Details"`,
		`aria-label="Canvas"`,
		`aria-label="Widget Types"`,
		`aria-label="Properties"`,
		"data-panel-right",
	} {
		i := strings.Index(html, want)
		if i < 0 {
			t.Fatalf("the panel lacks %q: %s", want, html)
		}
		if i < last {
			t.Errorf("%q stands before the action above it: %s", want, html)
		}
		last = i
	}
	if strings.Contains(html, `data-icon="deploy"`) {
		t.Errorf("the panel has two deployment buttons: %s", html)
	}
	if got := strings.Count(html, `data-icon="layers"`); got != 1 {
		t.Errorf("the panel has %d Deployments buttons, want 1: %s", got, html)
	}

	// One page is lit at a time, and the hover text says which one.
	if got := strings.Count(html, "background:var(--accent-bg)"); got != 1 {
		t.Errorf("the panel lights %d buttons while the scenes are shown, want 1: %s", got, html)
	}

	f.p.toggleImports(f.p.compoCtx)
	f.run()
	html = app.HTMLString(f.p.renderDeployBar())
	if got := strings.Count(html, "background:var(--accent-bg)"); got != 1 {
		t.Errorf("the panel lights %d buttons on the Imports page, want 1: %s", got, html)
	}
	if !strings.Contains(html, `aria-label="Close the Imports page"`) ||
		!strings.Contains(html, `aria-label="The scenes of the project"`) {
		t.Errorf("the Imports page is not the one lit: %s", html)
	}

	// The Scenes button is the way back from a page, and pressing it on the
	// scenes closes nothing.
	f.p.toggleScenes(f.p.compoCtx)
	f.run()
	if f.p.screen != screenScenes {
		t.Fatalf("the Scenes button left the mode on %q", f.p.screen)
	}
	html = app.HTMLString(f.p.renderDeployBar())
	if got := strings.Count(html, "background:var(--accent-bg)"); got != 1 {
		t.Errorf("the panel lights %d buttons after the way back, want 1: %s", got, html)
	}

	// The saved states and a page never shine together: with the history open
	// no page is lit and the saved-states button is.
	f.p.openHistory(f.p.compoCtx)
	f.run()
	html = app.HTMLString(f.p.renderDeployBar())
	if got := strings.Count(html, "background:var(--accent-bg)"); got != 1 {
		t.Errorf("the panel lights %d buttons with the history open, want the saved states alone: %s", got, html)
	}
	for _, want := range []string{
		`aria-label="Close the saved states"`,
		`aria-label="The scenes of the project"`,
		`aria-label="The libraries the project imports"`,
		`aria-label="The Tags of the project"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the panel lacks %q with the history open: %s", want, html)
		}
	}
}

// TestPanel_UnsavedChangesAreADot: a Draft with changes its saved states do not
// hold marks the saved-states button with a yellow dot — the theme draws it —
// and no line of text repeats it, as in the Library (task 101; ADR 0027).
func TestPanel_UnsavedChangesAreADot(t *testing.T) {
	f := startProject(t)
	f.p.OnBack = func() {}
	f.run()
	f.p.createScene(f.p.compoCtx)
	f.run()
	f.noToasts()
	if !f.p.hasUnsavedChanges() {
		t.Fatal("the new scene left the Draft clean")
	}

	html := app.HTMLString(f.p.renderDeployBar())
	if got := strings.Count(html, `data-saved-state-unsaved="1"`); got != 1 {
		t.Errorf("the panel draws %d marks of unsaved changes, want the saved-states dot alone: %s", got, html)
	}
	if got := strings.Count(html, `data-history-button="1"`); got != 1 {
		t.Errorf("the panel carries %d saved-states buttons: %s", got, html)
	}
	if strings.Contains(html, "Unsaved changes") {
		t.Errorf("the panel still writes the unsaved changes out: %s", html)
	}
}

// TestScreens_ProjectFileAndDeploymentsArePages: the two actions are pages of
// the mode now, not windows floating over the canvas (task 101): each opens
// above the scenes, is lit while shown, is named in the navigation line with
// its way back, and pressing its button again returns to the scenes.
func TestScreens_ProjectFileAndDeploymentsArePages(t *testing.T) {
	f := startProject(t)
	f.run()

	f.p.toggleProjectFile(f.p.compoCtx)
	f.run()
	if screen, returnsTo := f.p.ScreenShown(); f.p.screen != screenProjectFile || screen != "Project file" || returnsTo != "the scenes" {
		t.Fatalf("the Project file page: screen %q, shown %q, returning to %q", f.p.screen, screen, returnsTo)
	}
	html := app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-projectfile-page`) {
		t.Errorf("the Project file page is not a page: %s", html)
	}
	if strings.Contains(html, `data-canvas-grid`) {
		t.Errorf("the canvas is drawn under the Project file page: %s", html)
	}
	if !strings.Contains(html, `aria-label="Close the Project file page"`) {
		t.Errorf("the button does not name the way back: %s", html)
	}
	if got := strings.Count(html, "background:var(--accent-bg)"); got != 1 {
		t.Errorf("the page lights %d panel buttons, want the Project file one alone: %s", got, html)
	}

	f.p.toggleProjectFile(f.p.compoCtx)
	f.run()
	if screen, _ := f.p.ScreenShown(); f.p.screen != screenScenes || screen != "" {
		t.Fatalf("the second press left the mode on %q, showing %q", f.p.screen, screen)
	}
	if html := app.HTMLString(f.p.Render()); !strings.Contains(html, `data-scenes-list`) {
		t.Errorf("the scenes did not come back: %s", html)
	}

	f.p.toggleDeployments(f.p.compoCtx)
	f.run()
	if screen, returnsTo := f.p.ScreenShown(); f.p.screen != screenDeployments || screen != "Deployments" || returnsTo != "the scenes" {
		t.Fatalf("the Deployments page: screen %q, shown %q, returning to %q", f.p.screen, screen, returnsTo)
	}
	html = app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-deployments-page`) {
		t.Errorf("the Deployments page is not a page: %s", html)
	}
	if strings.Contains(html, `data-canvas-grid`) {
		t.Errorf("the canvas is drawn under the Deployments page: %s", html)
	}
	if !strings.Contains(html, `aria-label="Close the Deployments page"`) {
		t.Errorf("the button does not name the way back: %s", html)
	}

	f.p.toggleDeployments(f.p.compoCtx)
	f.run()
	if f.p.screen != screenScenes {
		t.Fatalf("the second press left the mode on %q", f.p.screen)
	}
}
