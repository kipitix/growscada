package library

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
)

// The four screens of a WidgetType (task 97): the HTML template and the script
// as code editors, the ports edited in place, the Input Data of this browser
// alone, and the live preview every screen carries.

// TestScreens_FieldsCarryTickAndCrossAndNoApplyButton: each screen applies its
// field by itself, so no screen has an Apply button; the tick and the cross of
// the field stand where it did (task 96, task 97).
func TestScreens_FieldsCarryTickAndCrossAndNoApplyButton(t *testing.T) {
	url, api := newServer(t)
	id := createTypeWithDescription(t, api, "Gauge", "")
	f := mount(t, url, api)
	f.run()
	openDetails(t, f, id)

	for _, screen := range []typeScreen{screenHTML, screenScript, screenInputPorts, screenInputData} {
		f.l.enterScreen(f.l.compoCtx, screen)
		html := app.HTMLString(f.l.Render())
		if strings.Contains(html, ">Apply<") {
			t.Errorf("the %q screen has an Apply button", screen)
		}
		switch screen {
		case screenHTML, screenScript:
			// The code is read in place: its pencil opens the editor, which
			// then carries the tick and the cross (task 101).
			if !strings.Contains(html, `data-type-code-edit="`+string(screen)+`"`) {
				t.Errorf("the %q screen has no pencil to edit its code", screen)
			}
			if strings.Contains(html, `data-type-edit-ok="1"`) {
				t.Errorf("the %q screen opens its editor before the pencil is pressed", screen)
			}
			f.l.startCodeEdit(f.l.compoCtx, screen)
			html = app.HTMLString(f.l.Render())
			if !strings.Contains(html, `data-type-edit-ok="1"`) || !strings.Contains(html, `data-type-edit-cancel="1"`) {
				t.Errorf("the %q editor has no tick and cross: %s", screen, html)
			}
		case screenInputPorts:
			// The head has the "+" alone: the tick and the cross belong to the
			// row a new port is typed into (task 101).
			if strings.Contains(html, `data-type-edit-ok="1"`) {
				t.Errorf("the ports screen keeps the head's tick: %s", html)
			}
			if !strings.Contains(html, `data-type-port-add-open="1"`) {
				t.Errorf("the ports screen has no way to add a port: %s", html)
			}
			f.l.startAddPort(f.l.compoCtx)
			html = app.HTMLString(f.l.Render())
			if !strings.Contains(html, `data-type-port-add-button="1"`) ||
				!strings.Contains(html, `data-type-port-add-cancel="1"`) {
				t.Errorf("the new port's row has no tick and cross: %s", html)
			}
			f.l.cancelAddPort(f.l.compoCtx)
		}
	}
}

// TestScreens_CodeFieldsWriteOnBlurAndSkipTheUnchanged: the HTML template and
// the script write their own screen, unchanged text sends nothing, and the
// cross puts the server's text back (task 97).
func TestScreens_CodeFieldsWriteOnBlurAndSkipTheUnchanged(t *testing.T) {
	url, api := newServer(t)
	id := createTypeWithDescription(t, api, "Gauge", "")
	f := mount(t, url, api)
	f.run()
	openDetails(t, f, id)

	f.l.enterScreen(f.l.compoCtx, screenHTML)
	before := f.l.draftVersion()
	f.l.commitCodeField(f.l.compoCtx, screenHTML) // the server's text as it is
	f.run()
	if got := f.l.draftVersion(); got != before {
		t.Errorf("an unchanged template raised the Draft's Version %d -> %d", before, got)
	}
	if len(f.e.TakeToasts()) != 0 {
		t.Error("an unchanged template wrote something")
	}

	f.l.edit.html = "<span class=\"dial\"></span>"
	f.l.commitCodeField(f.l.compoCtx, screenHTML)
	f.run()
	f.noToasts()
	if got := f.widgetType(id).HtmlTemplate; got != "<span class=\"dial\"></span>" {
		t.Errorf("the server's template %q", got)
	}

	f.l.enterScreen(f.l.compoCtx, screenScript)
	f.l.edit.script = "function update() { return 2 }"
	f.l.commitCodeField(f.l.compoCtx, screenScript)
	f.run()
	f.noToasts()
	if got := f.widgetType(id).Script; got != "function update() { return 2 }" {
		t.Errorf("the server's script %q", got)
	}

	f.l.edit.script = "typed but dropped"
	f.l.revertCodeField(f.l.compoCtx, screenScript)
	if got := f.l.edit.script; got != "function update() { return 2 }" {
		t.Errorf("the cross left %q in the script, want the server's", got)
	}
}

// TestScreens_PortsAreEditedInPlace: a port's name, type and description are
// edited on the screen and one of their blurs writes the whole list; a list
// left as the server has it sends nothing (task 96, task 97).
func TestScreens_PortsAreEditedInPlace(t *testing.T) {
	f, id := selected(t) // one port: value (integer)
	f.l.enterScreen(f.l.compoCtx, screenInputPorts)

	before := f.l.draftVersion()
	f.l.commitPorts(f.l.compoCtx)
	f.run()
	if got := f.l.draftVersion(); got != before {
		t.Errorf("an unchanged list raised the Draft's Version %d -> %d", before, got)
	}

	f.l.edit.ports[0].Name = "level"
	f.l.edit.ports[0].TypeHint = "string"
	f.l.edit.ports[0].Description = "The tank level"
	f.l.commitPorts(f.l.compoCtx)
	f.run()

	f.noToasts()
	wt := f.widgetType(id)
	if len(wt.InputPorts) != 1 {
		t.Fatalf("the server's ports: %+v", wt.InputPorts)
	}
	p := wt.InputPorts[0]
	if p.Name != "level" || p.TypeHint != "string" || p.Description != "The tank level" {
		t.Errorf("the server's port %+v", p)
	}
	if got := f.l.draftVersion(); got != wt.Version {
		t.Errorf("known version %d, server's %d", got, wt.Version)
	}
}

// TestScreens_PortsAreAddedAndRemovedAtOnce: the add and remove buttons write
// the list without an Apply, and a name the screen refuses sends nothing
// (task 96, task 97).
func TestScreens_PortsAreAddedAndRemovedAtOnce(t *testing.T) {
	f, id := selected(t)
	f.l.enterScreen(f.l.compoCtx, screenInputPorts)

	f.l.newPortName = "on"
	f.l.newPortType = "boolean"
	f.l.addPort(f.l.compoCtx)
	f.run()
	f.noToasts()
	wt := f.widgetType(id)
	if len(wt.InputPorts) != 2 || wt.InputPorts[1].Name != "on" || wt.InputPorts[1].TypeHint != "boolean" {
		t.Fatalf("the server's ports after the add: %+v", wt.InputPorts)
	}
	if f.l.newPortName != "" {
		t.Errorf("the add form kept its name %q", f.l.newPortName)
	}

	f.l.removePort(f.l.compoCtx, 0)
	f.run()
	f.noToasts()
	if got := f.widgetType(id).InputPorts; len(got) != 1 || got[0].Name != "on" {
		t.Errorf("the server's ports after the remove: %+v", got)
	}

	for _, name := range []string{"", "not a name", "on"} {
		before := f.widgetType(id).Version
		f.l.newPortName = name
		f.l.addPort(f.l.compoCtx)
		f.run()
		if f.l.portsError == "" {
			t.Errorf("the name %q was not refused here", name)
		}
		if got := f.widgetType(id).Version; got != before {
			t.Errorf("the name %q reached the server", name)
		}
	}
}

// TestScreens_PortsConflictKeepsTheTypedName: another tab moved the Draft; the
// rename of a port is refused, the typed name stays, the known Version follows
// the server's and the next blur sends it again (task 97, ADR 0016).
func TestScreens_PortsConflictKeepsTheTypedName(t *testing.T) {
	f, id := selected(t)
	wt := f.widgetType(id)
	if _, err := f.api.UpdateWidgetType(context.Background(), id, apiv0.UpdateWidgetTypeRequest{
		Name: "Theirs", HtmlTemplate: wt.HtmlTemplate, Script: wt.Script, ScriptLanguage: wt.ScriptLanguage,
		DefaultWidth: wt.DefaultWidth, DefaultHeight: wt.DefaultHeight, InputPorts: wt.InputPorts, Version: wt.Version,
	}); err != nil {
		t.Fatal(err)
	}
	theirs := f.widgetType(id)

	f.l.edit.ports[0].Name = "level"
	f.l.commitPorts(f.l.compoCtx)
	f.run()

	if got := f.oneToast(); got.Status != http.StatusConflict {
		t.Errorf("toast %+v: want the conflict", got)
	}
	if got := f.l.edit.ports[0].Name; got != "level" {
		t.Errorf("the typed port name left the field: %q", got)
	}
	if got, want := f.l.draftVersion(), theirs.Version; got != want {
		t.Errorf("known version %d, server's %d", got, want)
	}

	f.l.commitPorts(f.l.compoCtx)
	f.run()
	f.noToasts()
	if got := f.widgetType(id).InputPorts[0].Name; got != "level" {
		t.Errorf("the second write left the port %q", got)
	}
}

// TestScreens_UndoStopsTheWholeFieldAndKeepsTheScreen: a field's write is one
// DraftChange, so Undo takes the field back whole — not the characters typed —
// and leaves the type and the screen where they are; Redo brings it back
// (task 97, ADR 0017).
func TestScreens_UndoStopsTheWholeFieldAndKeepsTheScreen(t *testing.T) {
	f, id := selected(t)
	openDetails(t, f, id)
	f.l.enterScreen(f.l.compoCtx, screenHTML)

	f.l.edit.html = "<p>Once</p>"
	f.l.commitCodeField(f.l.compoCtx, screenHTML)
	f.run()
	f.noToasts()

	f.l.undoDraftChange(f.l.compoCtx)
	f.run()
	f.noToasts()
	f.event(apiv0.Event{Type: apiv0.EventWidgetTypeUpdated, ID: id.String(), LibraryID: f.l.libraryID.String()})
	f.run()

	if got := f.widgetType(id).HtmlTemplate; got != "<div></div>" {
		t.Errorf("the server's template after the undo: %q", got)
	}
	if got := f.l.edit.html; got != "<div></div>" {
		t.Errorf("the editor after the undo holds %q, want the server's template", got)
	}
	if f.l.screen != screenHTML || f.l.selectedID != id || !f.l.typeShown() {
		t.Errorf("the undo left screen %q of type %v (shown: %v), want the same screen",
			f.l.screen, f.l.selectedID, f.l.typeShown())
	}

	f.l.redoDraftChange(f.l.compoCtx)
	f.run()
	f.noToasts()
	f.event(apiv0.Event{Type: apiv0.EventWidgetTypeUpdated, ID: id.String(), LibraryID: f.l.libraryID.String()})
	f.run()

	if got := f.widgetType(id).HtmlTemplate; got != "<p>Once</p>" {
		t.Errorf("the server's template after the redo: %q", got)
	}
	if got := f.l.edit.html; got != "<p>Once</p>" {
		t.Errorf("the editor after the redo holds %q", got)
	}
}

// TestScreens_AWriteOfTheTypeLeft_LeavesTheTypeShownAlone: the way back stays
// open during a write, so the answer of one type's ports may come after another
// type is opened. The refusal and the restored list belong to the type left, and
// must not land in the editor of the type shown — which the next blur would then
// write to that type (task 97).
func TestScreens_AWriteOfTheTypeLeft_LeavesTheTypeShownAlone(t *testing.T) {
	f, first := selected(t) // one port: value
	second := createTypeWithDescription(t, f.api, "Lamp", "")
	f.l.loadList(f.l.compoCtx)
	f.run()
	openDetails(t, f, first)
	f.l.enterScreen(f.l.compoCtx, screenInputPorts)

	f.l.edit.ports = append(f.l.edit.ports,
		apiv0.InputPort{Name: "value", TypeHint: "integer"}, // a duplicate the server refuses
		apiv0.InputPort{Name: "on", TypeHint: "boolean"})
	f.l.removePort(f.l.compoCtx, 2) // the answer is in flight
	f.l.openType(f.l.compoCtx, second)
	f.run()

	if got := len(f.l.edit.ports); got != 0 {
		t.Errorf("the type shown has %d ports: the answer of the type left put a list in its editor", got)
	}
	if f.l.portsError != "" {
		t.Errorf("the refusal of the type left is shown on the type shown: %q", f.l.portsError)
	}
}

// TestInputData_LivesInLocalStorageOnly: an Input Data value is kept under the
// type's key in LocalStorage, changes no Draft Version and reaches no server
// (task 96, task 97).
func TestInputData_LivesInLocalStorageOnly(t *testing.T) {
	f, id := selected(t)
	f.l.enterScreen(f.l.compoCtx, screenInputData)
	before := f.widgetType(id).Version

	f.l.setInputValue(f.l.compoCtx, "value", "42")
	f.run()

	var stored map[string]string
	if err := f.l.compoCtx.LocalStorage().Get(inputDataKey(id), &stored); err != nil {
		t.Fatalf("read the Input Data of the type: %v", err)
	}
	if stored["value"] != "42" {
		t.Errorf("LocalStorage holds %+v, want the value 42", stored)
	}
	if got := f.l.selectedInputValues()["value"]; got != "42" {
		t.Errorf("the preview reads %q", got)
	}
	if got := f.widgetType(id).Version; got != before {
		t.Errorf("an Input Data value raised the server's Version %d -> %d", before, got)
	}
	f.noToasts()
}

// TestInputData_EachTypeKeepsItsOwnValues: the values belong to the type, so
// another type starts empty and the one before it has them back (task 96).
func TestInputData_EachTypeKeepsItsOwnValues(t *testing.T) {
	f, first := selected(t)
	f.l.setInputValue(f.l.compoCtx, "value", "42")

	second := createWidgetType(t, f.api, "Lamp")
	f.l.loadList(f.l.compoCtx)
	f.run()
	f.l.openType(f.l.compoCtx, second)
	f.run()
	if got := f.l.selectedInputValues(); len(got) != 0 {
		t.Errorf("the second type starts with %+v", got)
	}

	f.l.openType(f.l.compoCtx, first)
	f.run()
	if got := f.l.selectedInputValues()["value"]; got != "42" {
		t.Errorf("the first type's value is %q, want 42", got)
	}
}

// TestInputData_VanishedPortsAreDropped: a value of a port the type no longer
// declares is dropped from the screen and from LocalStorage (task 96).
func TestInputData_VanishedPortsAreDropped(t *testing.T) {
	f, id := selected(t)
	f.l.setInputValue(f.l.compoCtx, "value", "42")
	f.l.edit.ports = nil
	f.l.pruneInputValues()

	if got := f.l.selectedInputValues(); len(got) != 0 {
		t.Errorf("the vanished port's value is still shown: %+v", got)
	}
	if f.l.compoCtx.LocalStorage().Contains(inputDataKey(id)) {
		t.Error("LocalStorage keeps the key of a type without values")
	}
}

// TestInputData_PlaceholdersFollowTheTypeHint: an empty field hints at the
// value of its type (task 96).
func TestInputData_PlaceholdersFollowTheTypeHint(t *testing.T) {
	url, api := newServer(t)
	created, err := api.CreateWidgetType(context.Background(), apiv0.CreateWidgetTypeRequest{
		Name: "Mixed", HtmlTemplate: "<div></div>", Script: "function update() {}",
		ScriptLanguage: "javascript", DefaultWidth: 100, DefaultHeight: 50,
		InputPorts: []apiv0.InputPort{
			{Name: "count", TypeHint: "integer"},
			{Name: "on", TypeHint: "boolean"},
			{Name: "label", TypeHint: "string"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	f := mount(t, url, api)
	f.run()
	f.l.openType(f.l.compoCtx, created.ID)
	f.l.enterScreen(f.l.compoCtx, screenInputData)

	html := app.HTMLString(f.l.Render())
	for _, want := range []string{
		`data-type-input-data="count"`, `placeholder="0"`,
		`data-type-input-data="on"`,
		`data-type-input-data="label"`, `placeholder="hello"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the Input Data screen lacks %q: %s", want, html)
		}
	}
	// go-app's HTML encoder writes the string "true" as a bare boolean
	// attribute, so the browser gets the hint through setAttribute alone: the
	// hint itself is checked where it is made.
	if got := inputDataPlaceholder("boolean"); got != "true" {
		t.Errorf("the boolean hint is %q, want true", got)
	}
}

// TestPreview_WidthAndCollapsedStateAreKept: the dragged width and the phone's
// folded strip are remembered (task 95, task 96).
func TestPreview_WidthAndCollapsedStateAreKept(t *testing.T) {
	f, _ := selected(t)
	if got := f.l.preview.width; got != defaultPreviewWidth {
		t.Errorf("the preview starts %d px wide, want %d", got, defaultPreviewWidth)
	}

	f.l.preview.resizing = true
	f.l.preview.resizeStartWidth = defaultPreviewWidth
	f.l.preview.resizeStartX = 0
	f.l.preview.width = 420
	f.l.endPreviewResize(f.l.compoCtx)
	var width int
	if err := f.l.compoCtx.LocalStorage().Get(previewWidthKey, &width); err != nil || width != 420 {
		t.Errorf("LocalStorage holds the width %d (%v), want 420", width, err)
	}

	f.l.togglePreview(f.l.compoCtx)
	var collapsed bool
	if err := f.l.compoCtx.LocalStorage().Get(previewCollapsedKey, &collapsed); err != nil || !collapsed {
		t.Errorf("LocalStorage holds the folded strip %v (%v), want true", collapsed, err)
	}
	f.l.togglePreview(f.l.compoCtx)
	if err := f.l.compoCtx.LocalStorage().Get(previewCollapsedKey, &collapsed); err != nil || collapsed {
		t.Errorf("LocalStorage holds the folded strip %v (%v), want false", collapsed, err)
	}
}

// TestPreview_WaitsForTheDraftToStop: the preview is rebuilt a moment after the
// last change, and a draft that comes back to the document shown stops the wait
// (task 96).
func TestPreview_WaitsForTheDraftToStop(t *testing.T) {
	if previewDelay < 300*time.Millisecond || previewDelay > 500*time.Millisecond {
		t.Fatalf("the preview waits %v, want 300–500 ms", previewDelay)
	}

	p := &previewPane{TypeID: "type", HTML: "<div></div>", mounted: true}
	p.srcdoc = p.desired()

	p.HTML = "<p></p>"
	p.schedule()
	if p.timer == nil {
		t.Error("a changed draft scheduled no wait")
	}
	p.stop()

	p.HTML = "<div></div>"
	p.schedule()
	if p.timer != nil {
		t.Error("a draft back at the document shown still waits")
	}
}

// TestPreview_IsBuiltFromTheDraftNotTheServer: the document follows the draft
// the screen edits, its script and its Input Data (task 96).
func TestPreview_IsBuiltFromTheDraftNotTheServer(t *testing.T) {
	p := &previewPane{
		HTML:   "<b>draft</b>",
		Script: "function update() {}",
		Ports:  []apiv0.InputPort{{Name: "value", TypeHint: "integer"}},
		Inputs: map[string]string{"value": "7"},
	}
	doc := p.desired()
	for _, want := range []string{"<b>draft</b>", "function update() {}", `"value":7`} {
		if !strings.Contains(doc, want) {
			t.Errorf("the preview document lacks %q: %s", want, doc)
		}
	}
}

// TestScreens_HeaderStaysOnEveryScreen: the Draft's header — Save, Undo, Redo
// and the unsaved mark — is the same on all four screens (task 97).
func TestScreens_HeaderStaysOnEveryScreen(t *testing.T) {
	url, api := newServer(t)
	id := createTypeWithDescription(t, api, "Gauge", "")
	f := mount(t, url, api)
	f.run()
	openDetails(t, f, id)

	for _, screen := range []typeScreen{screenHTML, screenScript, screenInputPorts, screenInputData} {
		f.l.enterScreen(f.l.compoCtx, screen)
		html := app.HTMLString(f.l.Render())
		for _, want := range []string{"data-library-header", "data-draft-changes-bar", "The saved states of the library"} {
			if !strings.Contains(html, want) {
				t.Errorf("the %q screen's header lacks %q", screen, want)
			}
		}
	}
}

// TestScreens_CodeIsReadUntilItsPencil: the template and the script are read in
// place — no textarea, no tick — until their pencil or the code itself opens the
// editor, and a blur of unchanged text puts the screen back to reading (task
// 101).
func TestScreens_CodeIsReadUntilItsPencil(t *testing.T) {
	f, _ := selected(t)
	f.l.enterScreen(f.l.compoCtx, screenHTML)
	f.run()

	html := app.HTMLString(f.l.Render())
	if !strings.Contains(html, `data-type-code-read="html"`) || strings.Contains(html, `id="html-template"`) {
		t.Fatalf("the template is not read in place: %s", html)
	}
	if strings.Contains(html, `data-type-edit-ok="1"`) {
		t.Fatal("the tick stands before the editor is opened")
	}

	f.l.startCodeEdit(f.l.compoCtx, screenHTML)
	f.run()
	html = app.HTMLString(f.l.Render())
	if !strings.Contains(html, `id="html-template"`) || !strings.Contains(html, `data-type-edit-ok="1"`) {
		t.Fatalf("the pencil did not open the editor: %s", html)
	}

	f.l.commitCodeField(f.l.compoCtx, screenHTML)
	f.run()
	f.noToasts()
	if f.l.editingCode != "" {
		t.Errorf("an unchanged template left the editor open (%q)", f.l.editingCode)
	}
	if html = app.HTMLString(f.l.Render()); !strings.Contains(html, `data-type-code-read="html"`) {
		t.Errorf("the screen does not read the template again: %s", html)
	}
}

// TestScreens_PortsAreAddedFromThePlusAndRemovedByTheTrash: the head carries
// the "+" alone, which opens the row a port is typed into — its tick adds it,
// its cross drops the row — and a declared port ends in the red trash whose
// confirmation is a yes or no (task 101).
func TestScreens_PortsAreAddedFromThePlusAndRemovedByTheTrash(t *testing.T) {
	f, id := selected(t) // one port: value (integer)
	f.l.enterScreen(f.l.compoCtx, screenInputPorts)
	f.run()

	html := app.HTMLString(f.l.Render())
	for _, want := range []string{`data-type-port-add-open="1"`, `data-type-port-remove="1"`, `data-icon="trash"`} {
		if !strings.Contains(html, want) {
			t.Errorf("the ports screen lacks %q: %s", want, html)
		}
	}
	if strings.Contains(html, `data-type-port-draft`) {
		t.Fatalf("the new port's row is open before the + is pressed: %s", html)
	}

	f.l.startAddPort(f.l.compoCtx)
	f.run()
	html = app.HTMLString(f.l.Render())
	if !strings.Contains(html, `data-type-port-draft="1"`) || !strings.Contains(html, `type-new-port-name`) {
		t.Fatalf("the + did not open the new port's row: %s", html)
	}

	f.l.newPortName, f.l.newPortType, f.l.newPortDesc = "on", "boolean", "The switch"
	f.l.addPort(f.l.compoCtx)
	// The row closes at once: while the write flies there is no second row for
	// the port the list already holds (task 101).
	if f.l.addingPort {
		t.Error("the row of the port stays open while the write flies")
	}
	f.run()
	f.noToasts()
	if got := f.widgetType(id).InputPorts; len(got) != 2 || got[1].Name != "on" || got[1].TypeHint != "boolean" {
		t.Fatalf("the server's ports: %+v", got)
	}
	if f.l.addingPort {
		t.Error("the row of the added port stays open")
	}

	f.l.startRemovePort(f.l.compoCtx, 0)
	f.run()
	html = app.HTMLString(f.l.Render())
	for _, want := range []string{`data-confirm-dialog="1"`, `data-confirm-ok`, `data-confirm-cancel`, "value", ">Delete<", ">Cancel<"} {
		if !strings.Contains(html, want) {
			t.Errorf("the confirmation lacks %q: %s", want, html)
		}
	}
	if strings.Contains(html, `data-delete-input`) {
		t.Errorf("removing a port asks for its name: %s", html)
	}

	f.l.commitRemovePort(f.l.compoCtx)
	f.run()
	f.noToasts()
	if got := f.widgetType(id).InputPorts; len(got) != 1 || got[0].Name != "on" {
		t.Fatalf("the server's ports after the removal: %+v", got)
	}
}
