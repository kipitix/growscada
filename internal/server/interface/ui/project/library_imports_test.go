package project

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
)

// libraryWithState creates a library of its own with a WidgetType named
// "gauge" and saves its Draft as the library's first saved state.
func libraryWithState(t *testing.T, api *testAPI) (uuid.UUID, uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	lib, err := api.CreateLibrary(ctx, apiv0.CreateLibraryRequest{Name: "lib-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("create library: %v", err)
	}
	created, err := api.Library(lib.ID).CreateWidgetType(ctx, apiv0.CreateWidgetTypeRequest{
		Name: "gauge", HtmlTemplate: "<div></div>", ScriptLanguage: "javascript",
		DefaultWidth: 150, DefaultHeight: 70, InputPorts: []apiv0.InputPort{},
	})
	if err != nil {
		t.Fatalf("create widget type: %v", err)
	}
	if _, err := api.Library(lib.ID).SaveSavedState(ctx, apiv0.CreateSavedStateRequest{
		Version: created.Version, Title: "First save", Author: "Ada"}); err != nil {
		t.Fatalf("save saved state: %v", err)
	}
	return lib.ID, created.ID
}

// saveLibraryState saves the library's Draft as its next saved state after
// touching it: a Save of a Draft nothing was written to is a 409.
func saveLibraryState(t *testing.T, api *testAPI, libraryID uuid.UUID, title string) apiv0.SavedStateResponse {
	t.Helper()
	ctx := context.Background()
	state, err := api.Library(libraryID).DraftState(ctx)
	if err != nil {
		t.Fatalf("draft state: %v", err)
	}
	saved, err := api.Library(libraryID).SaveSavedState(ctx, apiv0.CreateSavedStateRequest{
		Version: state.Version, Title: title, Author: "Ada"})
	if err != nil {
		t.Fatalf("save saved state: %v", err)
	}
	return saved
}

// importOf asks the server what the project imports of the library.
func importOf(t *testing.T, api *testAPI, libraryID uuid.UUID) (apiv0.LibraryImportResponse, bool) {
	t.Helper()
	imports, err := api.Imports(context.Background())
	if err != nil {
		t.Fatalf("imports: %v", err)
	}
	for _, imported := range imports {
		if imported.LibraryID == libraryID {
			return imported, true
		}
	}
	return apiv0.LibraryImportResponse{}, false
}

// TestImportWindow_ListsTheLibrariesAndTheirSavedStates: the window shows every
// Library with what the project imports of it, and the saved states of the one
// opened, newest first, each with its title, Author and number of WidgetTypes
// (task 85_6).
func TestImportsPage_ListsTheLibrariesAndTheirSavedStates(t *testing.T) {
	f := startProject(t)
	f.run()
	libraryID, _ := libraryWithState(t, f.api)

	f.p.showScreen(f.p.compoCtx, screenImports)
	f.run()
	f.noToasts()
	html := app.HTMLString(f.p.Render())
	for _, want := range []string{
		`data-imports-list`, "Libraries",
		`data-import-library-row="` + libraryID.String() + `"`,
		`data-import-state="` + libraryID.String() + `"`,
		"not imported",
		"Select a library to import its saved state.",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the page does not show %q: %s", want, html)
		}
	}

	f.p.selectImportLibrary(f.p.compoCtx, libraryID)
	f.run()
	f.noToasts()
	html = app.HTMLString(f.p.Render())
	for _, want := range []string{
		"latest saved state #1",
		`data-import-filter`, "All labels",
		`data-import-saved-states="` + libraryID.String() + `"`,
		`data-import-saved-state="1"`,
		"First save", "Ada", "1 widget types",
		`data-import-saved-state-action="1"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the details of the library do not show %q: %s", want, html)
		}
	}

	f.p.backToImportsList()
	html = app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-imports-list`) {
		t.Errorf("the page has no list of the Libraries: %s", html)
	}
}

// TestImportWindow_NoLibrariesSaysSo: a server without libraries says how the
// list would fill, rather than showing an empty window (task 85_6).
func TestImportsPage_NoLibrariesSaysSo(t *testing.T) {
	f := startProject(t)
	f.run()
	f.p.showScreen(f.p.compoCtx, screenImports)
	f.run()
	f.noToasts()
	html := app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-import-no-libraries`) || !strings.Contains(html, "No libraries yet.") {
		t.Errorf("the empty window does not say there are no libraries: %s", html)
	}
}

// TestImportWindow_LibraryWithoutSavedStatesSaysHowToMakeOne: a Library that
// was never saved has nothing to import, and the window says so (task 85_6).
func TestImportsPage_LibraryWithoutSavedStatesSaysHowToMakeOne(t *testing.T) {
	f := startProject(t)
	f.run()
	lib, err := f.api.CreateLibrary(context.Background(), apiv0.CreateLibraryRequest{Name: "lib-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("create library: %v", err)
	}

	f.p.showScreen(f.p.compoCtx, screenImports)
	f.run()
	f.p.selectImportLibrary(f.p.compoCtx, lib.ID)
	f.run()
	f.noToasts()
	html := app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-import-no-saved-states`) ||
		!strings.Contains(html, "No saved states: save the library first.") {
		t.Errorf("the library without saved states does not say how to make one: %s", html)
	}
}

// TestImportWindow_ImportSwitchAndRemove: the row of a saved state imports it,
// the row of another switches the import and its own names the removal, and
// every answer rereads the panel, the palette and the Draft's state
// (task 85_6).
func TestImportsPage_ImportSwitchAndRemove(t *testing.T) {
	f := startProject(t)
	f.run()
	libraryID, typeID := libraryWithState(t, f.api)

	f.p.showScreen(f.p.compoCtx, screenImports)
	f.run()
	f.p.selectImportLibrary(f.p.compoCtx, libraryID)
	f.run()
	f.p.changeImport(libraryID, 1)
	f.run()
	f.noToasts()
	html := app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-import-provenance="1"`) || !strings.Contains(html, "saved state #1 First save · Ada") {
		t.Errorf("the panel does not show the import: %s", html)
	}
	if !strings.Contains(html, `data-import-current="1"`) {
		t.Errorf("the imported saved state is not marked as imported: %s", html)
	}
	if _, ok := importOf(t, f.api, libraryID); !ok {
		t.Fatal("the server does not hold the import")
	}
	if !hasWidgetType(f.p.widgetTypes, typeID) {
		t.Errorf("the palette does not hold the imported WidgetType: %+v", f.p.widgetTypes)
	}

	// Another saved state, with the types the library's Draft holds then.
	if _, err := f.api.Library(libraryID).UpdateWidgetType(context.Background(), typeID, apiv0.UpdateWidgetTypeRequest{
		Name: "gauge", HtmlTemplate: "<p></p>", ScriptLanguage: "javascript",
		DefaultWidth: 150, DefaultHeight: 70, InputPorts: []apiv0.InputPort{},
	}); err != nil {
		t.Fatalf("update widget type: %v", err)
	}
	saveLibraryState(t, f.api, libraryID, "Second save")
	f.p.selectImportLibrary(f.p.compoCtx, libraryID)
	f.run()
	f.p.changeImport(libraryID, 2)
	f.run()
	f.noToasts()
	html = app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-import-provenance="2"`) || !strings.Contains(html, "saved state #2 Second save · Ada") {
		t.Errorf("the switched import is not shown: %s", html)
	}
	if imported, ok := importOf(t, f.api, libraryID); !ok || imported.SavedStateNumber != 2 {
		t.Errorf("the server's import: %+v, %t; want saved state 2", imported, ok)
	}

	f.p.changeImport(libraryID, 0)
	f.run()
	f.noToasts()
	html = app.HTMLString(f.p.Render())
	if strings.Contains(html, `data-import-dot="`+libraryID.String()+`"`) {
		t.Errorf("the list still marks the import: %s", html)
	}
	if _, ok := importOf(t, f.api, libraryID); ok {
		t.Error("the server still holds the import")
	}
	if hasWidgetType(f.p.widgetTypes, typeID) {
		t.Errorf("the palette still holds the removed library's WidgetType: %+v", f.p.widgetTypes)
	}
}

// TestImportWindow_OrphaningSwitchIsRefusedNamingTheWidgets: a switch that
// would leave a Widget without its WidgetType writes nothing, and the toast
// names the Widget (task 85_6, ADR 0012).
func TestImportsPage_OrphaningSwitchIsRefusedNamingTheWidgets(t *testing.T) {
	f := startProject(t)
	f.run()
	libraryID, typeID := libraryWithState(t, f.api)
	if _, err := f.api.ImportLibrary(context.Background(), libraryID, apiv0.PutLibraryImportRequest{SavedState: 1}); err != nil {
		t.Fatalf("import: %v", err)
	}
	sceneID := createScene(t, f.api, "Main")
	createWidget(t, f.api, sceneID, typeID, "gauge-1")

	// The next saved state no longer holds the WidgetType.
	ctx := context.Background()
	if _, err := f.api.Library(libraryID).DeleteWidgetType(ctx, typeID, 0); err != nil {
		t.Fatalf("delete widget type: %v", err)
	}
	saveLibraryState(t, f.api, libraryID, "Without the gauge")

	f.p.showScreen(f.p.compoCtx, screenImports)
	f.run()
	f.p.selectImportLibrary(f.p.compoCtx, libraryID)
	f.run()
	f.p.changeImport(libraryID, 2)
	f.run()
	shown := f.oneToast()
	if !strings.Contains(shown.Title, "Cannot import saved state 2 of") {
		t.Errorf("the toast's title: %q", shown.Title)
	}
	if !strings.Contains(shown.Detail, "gauge-1") {
		t.Errorf("the toast does not name the Widget: %q", shown.Detail)
	}
	if imported, ok := importOf(t, f.api, libraryID); !ok || imported.SavedStateNumber != 1 {
		t.Errorf("the refused switch changed the import: %+v, %t", imported, ok)
	}
}

// TestImportWindow_FilterByLabel: the filter is the server's — GET
// …/saved-states?label=<id> —, All labels asks for every saved state, and the list
// of the libraries is never narrowed by it (task 85_3, task 85_6).
func TestImportsPage_FilterByLabel(t *testing.T) {
	url, api := newServer(t)
	log := &uriLog{}
	f := mountWith(t, url, api, &http.Client{Transport: log})
	f.run()
	libraryID, typeID := libraryWithState(t, api)
	if _, err := api.Library(libraryID).UpdateWidgetType(context.Background(), typeID, apiv0.UpdateWidgetTypeRequest{
		Name: "gauge", HtmlTemplate: "<p></p>", ScriptLanguage: "javascript",
		DefaultWidth: 150, DefaultHeight: 70, InputPorts: []apiv0.InputPort{},
	}); err != nil {
		t.Fatalf("update widget type: %v", err)
	}
	saveLibraryState(t, api, libraryID, "Second save")
	label, err := api.CreateLabel(context.Background(), "import-"+uuid.NewString()[:8], "#22c55e")
	if err != nil {
		t.Fatalf("create label: %v", err)
	}
	if _, err := api.Library(libraryID).AssignLabel(context.Background(), 2, label.ID); err != nil {
		t.Fatalf("assign label: %v", err)
	}

	f.p.showScreen(f.p.compoCtx, screenImports)
	f.run()
	f.p.selectImportLibrary(f.p.compoCtx, libraryID)
	f.run()
	f.noToasts()
	html := app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-import-saved-state="1"`) || !strings.Contains(html, `data-import-saved-state="2"`) {
		t.Errorf("All labels does not list every saved state: %s", html)
	}

	log.take()
	f.p.setImportLabel(f.p.compoCtx, label.ID)
	f.run()
	f.noToasts()
	html = app.HTMLString(f.p.Render())
	if strings.Contains(html, `data-import-saved-state="1"`) {
		t.Errorf("the label filter kept a saved state it does not mark: %s", html)
	}
	if !strings.Contains(html, `data-import-saved-state="2"`) {
		t.Errorf("the label filter dropped the saved state it marks: %s", html)
	}
	if !strings.Contains(html, `data-import-library-row="`+libraryID.String()+`"`) {
		t.Errorf("the label filter narrowed the list of libraries: %s", html)
	}
	asked := false
	for _, req := range log.take() {
		if strings.Contains(req, apiv0.SavedStatePath+"?"+apiv0.SavedStatesQueryLabel+"="+label.ID.String()) {
			asked = true
		}
	}
	if !asked {
		t.Errorf("the filter is not the server's: no GET with ?label=%s", label.ID)
	}

	f.p.setImportLabel(f.p.compoCtx, uuid.Nil)
	f.run()
	f.noToasts()
	html = app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-import-saved-state="1"`) || !strings.Contains(html, `data-import-saved-state="2"`) {
		t.Errorf("All labels does not bring every saved state back: %s", html)
	}
}

// TestImportWindow_AnotherClientsImportRereadsThePanel: an import another tab
// makes reaches the panel and the palette through library_import_created
// (task 85_6).
func TestImportsPage_AnotherClientsImportRereadsThePanel(t *testing.T) {
	f := startProject(t)
	f.run()
	libraryID, typeID := libraryWithState(t, f.api)
	if _, err := f.api.ImportLibrary(context.Background(), libraryID, apiv0.PutLibraryImportRequest{SavedState: 1}); err != nil {
		t.Fatalf("import: %v", err)
	}

	// The event of the Draft's write in the other tab.
	f.event(apiv0.Event{Type: apiv0.EventLibraryImportCreated, ID: libraryID.String()})
	f.noToasts()
	f.p.showScreen(f.p.compoCtx, screenImports)
	f.p.selectImportLibrary(f.p.compoCtx, libraryID)
	f.run()
	html := app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-import-dot="`+libraryID.String()+`"`) ||
		!strings.Contains(html, `data-import-provenance="1"`) {
		t.Errorf("the page did not follow the other tab's import: %s", html)
	}
	if !hasWidgetType(f.p.widgetTypes, typeID) {
		t.Errorf("the palette did not follow the other tab's import: %+v", f.p.widgetTypes)
	}
}

// hasWidgetType reports whether the palette holds the WidgetType typeID.
func hasWidgetType(palette []apiv0.WidgetTypeCopyResponse, typeID uuid.UUID) bool {
	for _, wt := range palette {
		if wt.ID == typeID {
			return true
		}
	}
	return false
}

// TestImportsPage_ArrangesTheLibraries: the list of every Library is the
// person's order — the setting the selection page arranges —, a drop stores it,
// and the list keeps it after the stored one is read again (task 103; ADR
// 0024).
func TestImportsPage_ArrangesTheLibraries(t *testing.T) {
	f := startProject(t)
	f.run()
	first, err := f.api.CreateLibrary(context.Background(), apiv0.CreateLibraryRequest{Name: "a-library"})
	if err != nil {
		t.Fatalf("create library: %v", err)
	}
	second, err := f.api.CreateLibrary(context.Background(), apiv0.CreateLibraryRequest{Name: "b-library"})
	if err != nil {
		t.Fatalf("create library: %v", err)
	}
	f.p.loadLibraries(f.p.compoCtx)
	f.run()

	if shown := f.p.shownLibraries(); len(shown) < 2 || shown[0].ID != first.ID {
		t.Fatalf("the list starts as %v, want the server's order", libraryIDs(shown))
	}
	f.p.moveLibrary(f.p.compoCtx, 0, 1)
	f.run()
	f.noToasts()

	if shown := f.p.shownLibraries(); len(shown) < 2 || shown[0].ID != second.ID || shown[1].ID != first.ID {
		t.Errorf("the list after the drop is %v, want the second Library first", libraryIDs(shown))
	}
	order, err := f.p.client.LibraryOrder(context.Background())
	if err != nil {
		t.Fatalf("read the stored order: %v", err)
	}
	if order.Version != 1 {
		t.Errorf("the stored order is at version %d, want 1", order.Version)
	}
	if len(order.LibraryIDs) < 2 || order.LibraryIDs[0] != second.ID || order.LibraryIDs[1] != first.ID {
		t.Errorf("the stored order is %v, want the second Library first", order.LibraryIDs)
	}

	f.p.loadLibraryOrder(f.p.compoCtx)
	f.run()
	if shown := f.p.shownLibraries(); len(shown) < 2 || shown[0].ID != second.ID {
		t.Errorf("the reread order is %v, want the second Library first", libraryIDs(shown))
	}
}

// TestImportsPage_ShowsAImportedLibraryWithADot: the list marks an imported
// Library with a blue dot and says which saved state it names, and a Library
// the project does not import carries no dot (task 103).
func TestImportsPage_ShowsAImportedLibraryWithADot(t *testing.T) {
	f := startProject(t)
	f.run()
	importedID, _ := libraryWithState(t, f.api)
	other, err := f.api.CreateLibrary(context.Background(), apiv0.CreateLibraryRequest{Name: "lib-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("create library: %v", err)
	}
	if _, err := f.api.ImportLibrary(context.Background(), importedID, apiv0.PutLibraryImportRequest{SavedState: 1}); err != nil {
		t.Fatalf("import: %v", err)
	}
	f.p.loadLibraries(f.p.compoCtx)
	f.p.loadImports(f.p.compoCtx)
	f.p.showScreen(f.p.compoCtx, screenImports)
	f.run()
	f.noToasts()

	html := app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-import-dot="`+importedID.String()+`"`) {
		t.Errorf("the imported Library carries no dot: %s", html)
	}
	if strings.Contains(html, `data-import-dot="`+other.ID.String()+`"`) {
		t.Errorf("a Library the project does not import carries the dot: %s", html)
	}
	if !strings.Contains(html, "saved state #1") {
		t.Errorf("the row does not name the imported saved state: %s", html)
	}
}

// TestImportsPage_PhoneShowsTheListThenTheDetails: a phone shows the list of
// the Libraries, then the details of the one chosen, and the way back returns
// to the list (task 103).
func TestImportsPage_PhoneShowsTheListThenTheDetails(t *testing.T) {
	f := startProject(t)
	f.run()
	libraryID, _ := libraryWithState(t, f.api)
	f.p.showScreen(f.p.compoCtx, screenImports)
	f.run()

	page := func() app.UI { return f.p.Render() }
	html := app.HTMLString(page())
	if !strings.Contains(html, `data-screen="list"`) {
		t.Errorf("the Imports page opens on %q, want the list", importsScreenOf(html))
	}
	f.p.selectImportLibrary(f.p.compoCtx, libraryID)
	f.run()
	html = app.HTMLString(page())
	if !strings.Contains(html, `data-screen="details"`) {
		t.Errorf("choosing a Library leaves the phone on %q", importsScreenOf(html))
	}
	if strings.Contains(html, `data-imports-back`) {
		t.Errorf("the details draw their own back arrow: %s", html)
	}
	// A phone's way back is the panel's arrow: it closes the details to the
	// list, and only then the page to the scenes.
	f.p.compact = true
	f.p.closeScreen()
	f.run()
	if html := app.HTMLString(page()); !strings.Contains(html, `data-screen="list"`) {
		t.Errorf("the panel's arrow left the phone on %q, want the list", importsScreenOf(html))
	}
	if f.p.screen != screenImports {
		t.Errorf("the panel's arrow closed the page %q, want the list of the Libraries", f.p.screen)
	}
	f.p.closeScreen()
	f.run()
	if f.p.screen != screenScenes {
		t.Errorf("the second press of the panel's arrow left %q, want the scenes", f.p.screen)
	}
}

// importsScreenOf is the data-screen attribute the Imports page states.
func importsScreenOf(html string) string {
	const marker = `data-screen="`
	i := strings.Index(html, marker)
	if i < 0 {
		return "no data-screen"
	}
	rest := html[i+len(marker):]
	j := strings.IndexByte(rest, '"')
	if j < 0 {
		return "unterminated data-screen"
	}
	return rest[:j]
}

// libraryIDs is the IDs of the Libraries in shown order, for a failure
// message.
func libraryIDs(libs []apiv0.LibraryListResponse) []string {
	ids := make([]string, len(libs))
	for i, l := range libs {
		ids[i] = l.Name
	}
	return ids
}
