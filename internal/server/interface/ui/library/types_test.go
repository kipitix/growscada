package library

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
)

// The list of WidgetTypes is the first screen of the library's editor (task
// 93): its rows, the creation that goes to the server at once, the selection
// the keyboard steps and the person's own order.

// createTypeWithDescription creates a WidgetType carrying a description, as
// another tab or growctl would.
func createTypeWithDescription(t *testing.T, api *testAPI, name, description string) uuid.UUID {
	t.Helper()
	created, err := api.CreateWidgetType(context.Background(), apiv0.CreateWidgetTypeRequest{
		Name: name, Description: description, HtmlTemplate: "<div></div>",
		Script: "function update() {}", ScriptLanguage: "javascript",
		DefaultWidth: 150, DefaultHeight: 70, InputPorts: []apiv0.InputPort{},
	})
	if err != nil {
		t.Fatalf("create widget type: %v", err)
	}
	return created.ID
}

// TestTypesPage_IsTheListAndAnEmptyWorkspace: the editor opens on the list —
// its header with Create and its rows of names and descriptions —, and the
// workspace beside it says no type is shown yet (task 93, task 94, task 101).
func TestTypesPage_IsTheListAndAnEmptyWorkspace(t *testing.T) {
	url, api := newServer(t)
	createTypeWithDescription(t, api, "Gauge", "Shows a dial")
	createTypeWithDescription(t, api, "Lamp", "")
	f := mount(t, url, api)
	f.run()

	html := app.HTMLString(f.l.Render())
	for _, want := range []string{
		`data-widget-type-library="` + api.ID().String() + `"`,
		"Widget types",
		`data-widget-type-create="1"`,
		`data-widget-type-rows`,
		"Gauge", "Shows a dial",
		"Lamp", "No description",
		`data-type-empty="1"`,
		"Select a Widget type to see its details.",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the editor page lacks %q: %s", want, html)
		}
	}
	for _, unwanted := range []string{`data-type-split="1"`, `data-type-details="1"`, `data-type-entry`, `data-widget-type-name-input`} {
		if strings.Contains(html, unwanted) {
			t.Errorf("the editor page shows %q without a type selected", unwanted)
		}
	}
}

// TestTypesPage_ScrollsOnAPhone: the rows are the list's own scrolling box, and
// a phone's targets are at least 44 px high, so the list fits a narrow screen
// under the Draft's header (task 93).
func TestTypesPage_ScrollsOnAPhone(t *testing.T) {
	url, api := newServer(t)
	for _, name := range []string{"Alpha", "Bravo", "Charlie"} {
		createTypeWithDescription(t, api, name, "")
	}
	f := mount(t, url, api)
	f.run()

	html := app.HTMLString(f.l.Render())
	for _, want := range []string{
		`[data-widget-type] [data-widget-type-rows]`,
		"overflow-y: auto",
		"@media (max-width: 720px)",
		"min-height: 56px",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the list page lacks %q", want)
		}
	}
	if got, want := strings.Count(html, `data-widget-type-row=`), 3; got != want {
		t.Errorf("the list shows %d rows, want %d", got, want)
	}
}

// TestTypesPage_ClickShowsTheTypeBesideTheList: a click on a row shows the type
// in the workspace beside the list, with the list still drawn and its row
// marked; a second click on the type already shown puts it back on its details
// (task 93, task 101).
func TestTypesPage_ClickShowsTheTypeBesideTheList(t *testing.T) {
	url, api := newServer(t)
	id := createTypeWithDescription(t, api, "Gauge", "Shows a dial")
	f := mount(t, url, api)
	f.run()

	f.l.clickType(f.l.compoCtx, id)
	f.run()
	if f.l.selectedID != id || !f.l.typeShown() {
		t.Fatalf("a click: selected %v, shown %v; want the type in the workspace", f.l.selectedID, f.l.typeShown())
	}
	html := app.HTMLString(f.l.Render())
	if !strings.Contains(html, `data-selected="1"`) {
		t.Errorf("the selected row is not marked: %s", html)
	}
	if !strings.Contains(html, " aria-selected") {
		t.Errorf("the selected row carries no aria-selected: %s", html)
	}
	for _, want := range []string{`data-type-split="1"`, `data-type-name`, "Gauge", "HTML Template"} {
		if !strings.Contains(html, want) {
			t.Errorf("the workspace lacks %q: %s", want, html)
		}
	}
	if !strings.Contains(html, `role="listbox"`) {
		t.Error("the list left the page when a type opened")
	}
	if strings.Contains(html, `data-type-empty="1"`) {
		t.Error("the empty workspace note is drawn beside an open type")
	}

	f.l.enterScreen(f.l.compoCtx, screenHTML)
	f.l.clickType(f.l.compoCtx, id)
	f.run()
	if f.l.screen != screenDetails {
		t.Errorf("a click on the shown type left the screen %q, want its details", f.l.screen)
	}
}

// TestEditorPage_ThreeColumnsOnADesktopOneOnAPhone: the list, the workspace of
// the type shown and the preview stand side by side, and a phone shows the list
// or the workspace alone — the type opens over the list there (task 101).
func TestEditorPage_ThreeColumnsOnADesktopOneOnAPhone(t *testing.T) {
	url, api := newServer(t)
	id := createTypeWithDescription(t, api, "Gauge", "")
	f := mount(t, url, api)
	f.run()
	f.l.openType(f.l.compoCtx, id)
	f.run()

	html := app.HTMLString(f.l.Render())
	for _, want := range []string{
		`data-type-page="1"`,
		`data-type-open="1"`,
		`data-type-split="1"`,
		`data-type-preview="1"`,
		`role="listbox"`,
		`[data-type-page] {`,
		`flex: 0 0 300px`,
		`[data-type-page][data-type-open=`,
		`[data-type-split]`,
		`[data-type-split] {`,
		`overflow-y: auto !important`,
		`[data-type-code] {`,
		`height: 45vh`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the editor page lacks %q: %s", want, html)
		}
	}

	f.l.closeType()
	f.run()
	html = app.HTMLString(f.l.Render())
	for _, want := range []string{`data-type-open="0"`, `data-type-empty="1"`, `role="listbox"`} {
		if !strings.Contains(html, want) {
			t.Errorf("the list alone lacks %q: %s", want, html)
		}
	}
	for _, unwanted := range []string{`data-type-split="1"`, `data-type-preview="1"`} {
		if strings.Contains(html, unwanted) {
			t.Errorf("the list alone still draws %q", unwanted)
		}
	}
}

// TestCreate_OpensTheTypeWithItsNameInEditing: Create ("+") creates the type at
// once — default name and template, no draft row and no form — and opens it
// with the name field in editing, before the list is reread (task 93).
func TestCreate_OpensTheTypeWithItsNameInEditing(t *testing.T) {
	url, api := newServer(t)
	f := mount(t, url, api)

	f.l.createItem(f.l.compoCtx)
	f.run()

	f.noToasts()
	list, err := api.ListWidgetTypes(context.Background())
	if err != nil || len(list) != 1 {
		t.Fatalf("server widget types: %+v, %v", list, err)
	}
	created := list[0]
	if created.Name != "New Widget Type" || created.HtmlTemplate != defaultHTML || created.Script != defaultScript {
		t.Errorf("the created type: %+v", created)
	}
	if !f.l.typeShown() || f.l.selectedID != created.ID || f.l.editingID != created.ID {
		t.Errorf("shown %v, selected %v, editing %v: want the new type open with its name in editing",
			f.l.typeShown(), f.l.selectedID, f.l.editingID)
	}
	if it, ok := f.l.findItem(created.ID); !ok || it.Name != "New Widget Type" {
		t.Errorf("the list holds %+v: the answer was not added at once", it)
	}
	page := app.HTMLString(f.l.Render())
	if !strings.Contains(page, `data-type-name-input`) || !strings.Contains(page, `value="New Widget Type"`) {
		t.Errorf("the name field is not in editing: %s", page)
	}
}

// TestTypesPage_KeyboardStepsAndMoves: the arrows step the selection and Alt
// with an arrow moves the selected type (task 93; task 99).
func TestTypesPage_KeyboardStepsAndMoves(t *testing.T) {
	url, api := newServer(t)
	alpha := createTypeWithDescription(t, api, "Alpha", "")
	bravo := createTypeWithDescription(t, api, "Bravo", "")
	f := mount(t, url, api)
	f.run()

	f.l.selectType(f.l.compoCtx, alpha)
	f.l.stepTypeSelection(f.l.compoCtx, 1)
	if f.l.selectedID != bravo {
		t.Fatalf("selected %v after one step, want Bravo", f.l.selectedID)
	}
	f.l.stepTypeSelection(f.l.compoCtx, 1) // clamped at the last
	if f.l.selectedID != bravo {
		t.Errorf("selected %v at the end, want Bravo", f.l.selectedID)
	}

	f.l.moveSelectedType(f.l.compoCtx, -1)
	f.run()
	f.noToasts()
	order, err := api.WidgetTypeOrder(context.Background(), api.ID())
	if err != nil {
		t.Fatal(err)
	}
	if len(order.WidgetTypeIDs) != 2 || order.WidgetTypeIDs[0] != bravo || order.WidgetTypeIDs[1] != alpha {
		t.Errorf("stored order %v, want Bravo first", order.WidgetTypeIDs)
	}
}

// TestTypesOrder_StoredOrderFirstThenByName: the IDs the person placed come
// first in their order, the rest by name, and an ID the list does not have is
// ignored (task 99, ADR 0024).
func TestTypesOrder_StoredOrderFirstThenByName(t *testing.T) {
	url, api := newServer(t)
	charlie := createTypeWithDescription(t, api, "Charlie", "")
	alpha := createTypeWithDescription(t, api, "Alpha", "")
	bravo := createTypeWithDescription(t, api, "Bravo", "")
	f := mount(t, url, api)
	f.run()
	if _, err := api.SetWidgetTypeOrder(context.Background(), api.ID(), 0, []uuid.UUID{charlie, uuid.New(), bravo}); err != nil {
		t.Fatal(err)
	}
	f.l.loadTypeOrder(f.l.compoCtx)
	f.run()

	var got []uuid.UUID
	for _, it := range f.l.shownTypes() {
		got = append(got, it.ID)
	}
	want := []uuid.UUID{charlie, bravo, alpha}
	if len(got) != len(want) {
		t.Fatalf("the list shows %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("the list shows %v, want %v", got, want)
		}
	}
}

// TestTypesOrder_DragStoresTheWholeOrder: a drop stores every shown ID at once,
// in the new arrangement, and keeps the Version the server stored (task 99).
func TestTypesOrder_DragStoresTheWholeOrder(t *testing.T) {
	url, api := newServer(t)
	alpha := createTypeWithDescription(t, api, "Alpha", "")
	bravo := createTypeWithDescription(t, api, "Bravo", "")
	charlie := createTypeWithDescription(t, api, "Charlie", "")
	f := mount(t, url, api)
	f.run()

	f.l.moveType(f.l.compoCtx, 0, 2)
	f.run()

	f.noToasts()
	order, err := api.WidgetTypeOrder(context.Background(), api.ID())
	if err != nil {
		t.Fatal(err)
	}
	if len(order.WidgetTypeIDs) != 3 || order.WidgetTypeIDs[0] != bravo || order.WidgetTypeIDs[2] != alpha {
		t.Errorf("stored order %v, want Bravo, Charlie, Alpha", order.WidgetTypeIDs)
	}
	if f.l.typeOrder.Version != order.Version {
		t.Errorf("the page keeps order version %d, the server's is %d", f.l.typeOrder.Version, order.Version)
	}
	shown := f.l.shownTypes()
	if len(shown) != 3 || shown[0].ID != bravo || shown[1].ID != charlie || shown[2].ID != alpha {
		t.Errorf("the page lists %v after the drop", shown)
	}
}

// TestTypesOrder_RefusedMoveComesBack: a refused write — a stale Version, say —
// puts the previous arrangement back and says so (task 99).
func TestTypesOrder_RefusedMoveComesBack(t *testing.T) {
	url, api := newServer(t)
	createTypeWithDescription(t, api, "Alpha", "")
	createTypeWithDescription(t, api, "Bravo", "")
	f := mount(t, url, api)
	f.run()

	f.l.typeOrder.Version = 99 // the server never stored this one
	before := f.l.shownTypes()
	f.l.moveType(f.l.compoCtx, 0, 1)
	f.run()

	if got := f.oneToast(); got.Status != http.StatusConflict {
		t.Errorf("toast %+v: want the settings conflict", got)
	}
	if f.l.savingTypeOrder {
		t.Error("a refused write left the page saving")
	}
	shown := f.l.shownTypes()
	if len(shown) != len(before) || shown[0].ID != before[0].ID || shown[1].ID != before[1].ID {
		t.Errorf("the page lists %v after the refusal, want %v", shown, before)
	}
	order, err := api.WidgetTypeOrder(context.Background(), api.ID())
	if err != nil {
		t.Fatal(err)
	}
	if len(order.WidgetTypeIDs) != 0 {
		t.Errorf("the refused write stored %v", order.WidgetTypeIDs)
	}
}

// TestTypesOrder_UnavailableOffersNoDrag: a server without the per-library
// order leaves the list by name and shows no handle (task 99).
func TestTypesOrder_UnavailableOffersNoDrag(t *testing.T) {
	url, api := newServer(t)
	createTypeWithDescription(t, api, "Bravo", "")
	createTypeWithDescription(t, api, "Alpha", "")
	f := mount(t, url, api)
	f.run()

	if !f.l.sortableTypes() {
		t.Fatal("the list offers no drag while the server keeps the order")
	}
	f.l.typeOrderUnavailable = true

	html := app.HTMLString(f.l.Render())
	if strings.Contains(html, `data-widget-type-grip="1"`) {
		t.Errorf("the list shows a handle without a server that keeps the order: %s", html)
	}
	if got, want := strings.Count(html, `data-widget-type-grip-space="1"`), 2; got != want {
		t.Errorf("the list keeps %d grip columns, want %d", got, want)
	}
	if shown := f.l.shownTypes(); shown[0].Name != "Alpha" {
		t.Errorf("the list shows %v, want them by name", shown)
	}
}

// TestTypePage_ItsActionsAreSizedLikeThePickers: the pencil of the name and the
// tick and the cross of its edit carry the picker's quiet markers and the rules
// that give them a square — 44 px on a phone — so a tap reaches them (task 93;
// task 82).
func TestTypePage_ItsActionsAreSizedLikeThePickers(t *testing.T) {
	url, api := newServer(t)
	id := createTypeWithDescription(t, api, "Gauge", "")
	f := mount(t, url, api)
	f.run()
	f.l.openType(f.l.compoCtx, id)
	f.run()

	page := app.HTMLString(f.l.Render())
	for _, want := range []string{
		`data-type-quiet="1"`,
		`[data-library-type-name] [data-type-quiet]`,
		`[data-library-type-name] [data-type-edit-actions]`,
		`[data-library-type-name] [data-type-edit-action]`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the type page lacks %q", want)
		}
	}

	f.l.startEditing(id, "Gauge")
	f.run()
	page = app.HTMLString(f.l.Render())
	if got, want := strings.Count(page, `data-type-edit-action="1"`), 2; got != want {
		t.Errorf("the open name edit shows %d action squares, want %d", got, want)
	}
}

// TestTypesTrail_NamesTheListAndTheType: the navigation line names the list and,
// above it, the type; closing to a level leaves that level shown (task 93).
func TestTypesTrail_NamesTheListAndTheType(t *testing.T) {
	url, api := newServer(t)
	id := createTypeWithDescription(t, api, "Gauge", "")
	f := mount(t, url, api)
	f.run()
	if got := f.l.Trail(); len(got) != 1 || got[0] != "Widget types" {
		t.Fatalf("the trail on the list: %v", got)
	}

	f.l.openType(f.l.compoCtx, id)
	if got := f.l.Trail(); len(got) != 3 || got[0] != "Widget types" || got[1] != "Gauge" || got[2] != "Details" {
		t.Fatalf("the trail on the type: %v", got)
	}

	f.l.openHistory()
	if got := f.l.Trail(); len(got) != 4 || got[3] != "Saved states" {
		t.Fatalf("the trail over the history: %v", got)
	}
	f.l.CloseTrailTo(1)
	if got := f.l.Trail(); len(got) != 3 || !f.l.typeShown() || f.l.historyScreen {
		t.Fatalf("closing to the type: %v, shown %v, history %v", got, f.l.typeShown(), f.l.historyScreen)
	}
	f.l.CloseTrailTo(0)
	if got := f.l.Trail(); len(got) != 1 || f.l.typeShown() {
		t.Fatalf("closing to the list: %v, shown %v", got, f.l.typeShown())
	}
}

// TestTypesPage_DeletedTypeLeavesItsPage: a type deleted elsewhere closes its
// page and leaves the list, so a page of a type that no longer exists is not
// shown (task 93; task 95 says so for the details).
func TestTypesPage_DeletedTypeLeavesItsPage(t *testing.T) {
	url, api := newServer(t)
	id := createTypeWithDescription(t, api, "Gauge", "")
	f := mount(t, url, api)
	f.run()
	f.l.openType(f.l.compoCtx, id)
	if !f.l.typeShown() {
		t.Fatal("the type did not open in the workspace")
	}
	version := f.l.draftVersion()
	if _, err := api.DeleteWidgetType(context.Background(), id, version); err != nil {
		t.Fatalf("delete widget type: %v", err)
	}

	f.l.loadList(f.l.compoCtx)
	f.run()

	if f.l.typeShown() || f.l.selectedID != uuid.Nil {
		t.Errorf("the workspace shows a type %v with selection %v after the delete", f.l.typeShown(), f.l.selectedID)
	}
}

// TestTypesList_LiveUpdateKeepsSelectionAndOrder: a list reread after a change
// made elsewhere keeps the selection and the person's arrangement (task 93;
// tasks 61 and 63 keep the versions and the events as they were).
func TestTypesList_LiveUpdateKeepsSelectionAndOrder(t *testing.T) {
	url, api := newServer(t)
	alpha := createTypeWithDescription(t, api, "Alpha", "")
	bravo := createTypeWithDescription(t, api, "Bravo", "")
	f := mount(t, url, api)
	f.run()
	if _, err := api.SetWidgetTypeOrder(context.Background(), api.ID(), 0, []uuid.UUID{bravo, alpha}); err != nil {
		t.Fatal(err)
	}
	f.l.loadTypeOrder(f.l.compoCtx)
	f.l.selectType(f.l.compoCtx, alpha)
	f.run()

	wt, err := api.GetWidgetType(context.Background(), alpha)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := api.UpdateWidgetType(context.Background(), alpha, apiv0.UpdateWidgetTypeRequest{
		Name: "Renamed", HtmlTemplate: wt.HtmlTemplate, Script: wt.Script, ScriptLanguage: wt.ScriptLanguage,
		DefaultWidth: wt.DefaultWidth, DefaultHeight: wt.DefaultHeight, InputPorts: wt.InputPorts, Version: wt.Version,
	}); err != nil {
		t.Fatal(err)
	}

	f.l.loadList(f.l.compoCtx)
	f.run()

	shown := f.l.shownTypes()
	if len(shown) != 2 || shown[0].ID != bravo || shown[1].Name != "Renamed" {
		t.Errorf("the list after the event: %v", shown)
	}
	if f.l.selectedID != alpha {
		t.Errorf("selected %v after the event, want Alpha", f.l.selectedID)
	}
}
