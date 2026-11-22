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

// The details of a WidgetType are its hub (task 95): name and description
// edited in place, the language read-only, the size applied on blur, the live
// preview, the four ways into its screens and Delete.

// openDetails opens the type id on its details and consumes what the open
// started.
func openDetails(t *testing.T, f *fixture, id uuid.UUID) {
	t.Helper()
	f.l.openType(f.l.compoCtx, id)
	f.run()
	if !f.l.typeShown() || f.l.screen != screenDetails {
		t.Fatalf("the type workspace: shown %v, screen %q", f.l.typeShown(), f.l.screen)
	}
}

// TestDetails_ShowsTheTypeAsAHub: the details carry the name, the description,
// the script language, the size, the preview and Delete, and no Apply button:
// every field applies on its own. The ways into the screens are the tabs of the
// panel, so the details name none of them (task 95, task 96, task 101).
func TestDetails_ShowsTheTypeAsAHub(t *testing.T) {
	url, api := newServer(t)
	id := createTypeWithDescription(t, api, "Gauge", "Shows a dial")
	f := mount(t, url, api)
	f.run()
	openDetails(t, f, id)

	html := app.HTMLString(f.l.Render())
	for _, want := range []string{
		`data-type-details="1"`,
		`data-type-name="1"`, "Gauge",
		`data-type-description="1"`, "Shows a dial",
		`data-type-language="1"`, "javascript",
		`data-type-size="width"`, `data-type-size="height"`,
		`data-type-preview="1"`, `data-type-preview-divider="1"`, `data-type-preview-body="1"`,
		`data-type-delete="1"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the details lack %q: %s", want, html)
		}
	}
	if strings.Contains(html, "Apply") {
		t.Errorf("the details carry an Apply button: %s", html)
	}
	// The screens are not drawn beside the details: each is a screen of its own.
	if !strings.Contains(html, `data-type-screen="details"`) {
		t.Errorf("the details name no screen: %s", html)
	}
	for _, unwanted := range []string{`data-type-entry`, "HTML Template · ", "Input Ports · 0"} {
		if strings.Contains(html, unwanted) {
			t.Errorf("the details show %q", unwanted)
		}
	}
}

// TestDetails_DescriptionSavesOnBlurOnly: an unchanged description sends
// nothing, a changed one sends the whole definition with it, and the field
// closes on the answer (task 95).
func TestDetails_DescriptionSavesOnBlurOnly(t *testing.T) {
	url, api := newServer(t)
	id := createTypeWithDescription(t, api, "Gauge", "Shows a dial")
	f := mount(t, url, api)
	f.run()
	openDetails(t, f, id)
	before := f.l.draftVersion()

	f.l.startDescriptionEdit(f.l.compoCtx)
	f.l.commitDescription(f.l.compoCtx) // unchanged
	f.run()
	if got := f.l.draftVersion(); got != before {
		t.Errorf("an unchanged description raised the Draft's Version %d -> %d", before, got)
	}
	if f.l.descEditing {
		t.Error("an unchanged description left the field open")
	}

	f.l.startDescriptionEdit(f.l.compoCtx)
	f.l.descValue = "Shows a needle"
	f.l.commitDescription(f.l.compoCtx)
	f.run()

	f.noToasts()
	if got := f.widgetType(id).Description; got != "Shows a needle" {
		t.Errorf("the server's description %q", got)
	}
	if f.l.descEditing {
		t.Error("the description is still being edited after its write")
	}
	if got := f.findItemOrFail(t, id).Description; got != "Shows a needle" {
		t.Errorf("the details show the description %q", got)
	}
}

// findItemOrFail is the list's copy of the type id, which the details read.
func (f *fixture) findItemOrFail(t *testing.T, id uuid.UUID) apiv0.WidgetTypeResponse {
	t.Helper()
	it, ok := f.l.findItem(id)
	if !ok {
		t.Fatalf("the list lost the WidgetType %v", id)
	}
	return it
}

// TestDetails_SizeAppliesOnBlurAndKeepsTheTextOfARefusal: the two size numbers
// apply together when a field loses the focus, unchanged numbers send nothing,
// and a refusal the server makes keeps the numbers typed with its message under
// the row (task 95).
func TestDetails_SizeAppliesOnBlurAndKeepsTheTextOfARefusal(t *testing.T) {
	url, api := newServer(t)
	id := createTypeWithDescription(t, api, "Gauge", "")
	f := mount(t, url, api)
	f.run()
	openDetails(t, f, id)

	f.l.commitSize(f.l.compoCtx) // the server's numbers as they are
	f.run()
	f.noToasts()

	f.l.sizeWidth, f.l.sizeHeight = "240", "120"
	f.l.commitSize(f.l.compoCtx)
	f.run()
	f.noToasts()
	wt := f.widgetType(id)
	if wt.DefaultWidth != 240 || wt.DefaultHeight != 120 {
		t.Errorf("the server's size %dx%d", wt.DefaultWidth, wt.DefaultHeight)
	}

	f.l.sizeWidth = "0"
	f.l.commitSize(f.l.compoCtx)
	f.run()
	f.noToasts() // a 400 is under the field, not a toast
	if f.l.sizeError == "" {
		t.Error("the refused size shows no message under the row")
	}
	if f.l.sizeWidth != "0" {
		t.Errorf("the refused size field shows %q: the typed number was lost", f.l.sizeWidth)
	}
	if f.widgetType(id).DefaultWidth != 240 {
		t.Error("the refused size reached the server")
	}

	html := app.HTMLString(f.l.Render())
	if !strings.Contains(html, `data-type-error="1"`) {
		t.Errorf("the refusal is not shown under the size row: %s", html)
	}
	f.l.revertSize(f.l.compoCtx)
	if f.l.sizeWidth != "240" || f.l.sizeError != "" {
		t.Errorf("Esc left %q and %q, want the server's 240 and no error", f.l.sizeWidth, f.l.sizeError)
	}
}

// TestDetails_NameConflictKeepsTheTextAndRereads: another tab moved the Draft;
// the write is refused with the out-of-date toast, the typed name stays in the
// open field, the known Version follows the server's and the next blur sends
// the name again (task 95; ADR 0016).
func TestDetails_NameConflictKeepsTheTextAndRereads(t *testing.T) {
	url, api := newServer(t)
	id := createTypeWithDescription(t, api, "Gauge", "")
	f := mount(t, url, api)
	f.run()
	openDetails(t, f, id)

	wt := f.widgetType(id)
	if _, err := api.UpdateWidgetType(context.Background(), id, apiv0.UpdateWidgetTypeRequest{
		Name: "Theirs", HtmlTemplate: wt.HtmlTemplate, Script: wt.Script, ScriptLanguage: wt.ScriptLanguage,
		DefaultWidth: wt.DefaultWidth, DefaultHeight: wt.DefaultHeight, InputPorts: wt.InputPorts, Version: wt.Version,
	}); err != nil {
		t.Fatal(err)
	}
	theirs := f.widgetType(id)

	f.l.startEditing(id, "Gauge")
	f.l.editingName = "Mine"
	f.l.commitEdit(f.l.compoCtx)
	f.run()

	got := f.oneToast()
	if got.Status != http.StatusConflict || !strings.Contains(got.Title, "Changes are out of date") {
		t.Errorf("toast %+v: want the out-of-date conflict", got)
	}
	if f.l.editingID != id || f.l.editingName != "Mine" {
		t.Errorf("the field after the conflict: editing %v, text %q; want it open with the typed name", f.l.editingID, f.l.editingName)
	}
	if f.l.draftVersion() != theirs.Version {
		t.Errorf("the known Version %d, the server's %d", f.l.draftVersion(), theirs.Version)
	}
	if html := app.HTMLString(f.l.Render()); !strings.Contains(html, `value="Mine"`) {
		t.Errorf("the typed name left the field: %s", html)
	}

	f.l.commitEdit(f.l.compoCtx) // the next blur sends it again
	f.run()
	f.noToasts()
	if name := f.widgetType(id).Name; name != "Mine" {
		t.Errorf("the second write left the name %q", name)
	}
}

// TestDetails_NameRefusedAsEmptyStaysOpen: a name the server would refuse is
// refused here first, with the field open and nothing sent (task 95).
func TestDetails_NameRefusedAsEmptyStaysOpen(t *testing.T) {
	url, api := newServer(t)
	id := createTypeWithDescription(t, api, "Gauge", "")
	f := mount(t, url, api)
	f.run()
	openDetails(t, f, id)
	before := f.l.draftVersion()

	f.l.startEditing(id, "Gauge")
	f.l.editingName = "   "
	f.l.commitEdit(f.l.compoCtx)
	f.run()

	f.noToasts()
	if f.l.editingID != id || f.l.nameError == "" {
		t.Errorf("an empty name: editing %v, error %q; want the field open with a message", f.l.editingID, f.l.nameError)
	}
	if got := f.l.draftVersion(); got != before {
		t.Errorf("an empty name reached the server: the Draft's Version %d -> %d", before, got)
	}
}

// TestDetails_DeleteAsksTheNameAndReturnsToTheList: Delete opens the
// confirmation, a name that does not match removes nothing, and the typed name
// deletes the type and leaves the list shown (task 95, task 82).
func TestDetails_DeleteAsksTheNameAndReturnsToTheList(t *testing.T) {
	url, api := newServer(t)
	id := createTypeWithDescription(t, api, "Gauge", "")
	f := mount(t, url, api)
	f.run()
	openDetails(t, f, id)

	f.l.startDelete(f.l.compoCtx)
	html := app.HTMLString(f.l.Render())
	for _, want := range []string{`data-delete-confirm-panel="1"`, `data-delete-input="1"`, "to confirm:"} {
		if !strings.Contains(html, want) {
			t.Errorf("the confirmation lacks %q: %s", want, html)
		}
	}

	f.l.confirm.Value = "Gaug"
	f.l.commitDelete(f.l.compoCtx)
	f.run()
	if f.widgetType(id).Name != "Gauge" {
		t.Fatal("a name that does not match deleted the type")
	}
	if !f.l.confirm.Open || f.l.confirm.Error == "" {
		t.Errorf("the refusal left deleting %v, error %q", f.l.confirm.Open, f.l.confirm.Error)
	}

	f.l.confirm.Value = "Gauge"
	f.l.commitDelete(f.l.compoCtx)
	f.run()

	f.noToasts()
	if _, err := f.api.GetWidgetType(context.Background(), id); err == nil {
		t.Error("the type is still on the server")
	}
	if f.l.typeShown() || f.l.selectedID != uuid.Nil {
		t.Errorf("after the delete: shown %v, selected %v; want the list", f.l.typeShown(), f.l.selectedID)
	}
	if got := f.l.Trail(); len(got) != 1 || got[0] != contentName {
		t.Errorf("the trail after the delete: %v", got)
	}
}

// TestScreens_EntriesOpenTheirScreenAndBackReturnsToTheDetails: each of the
// four entries opens the screen it names, the screen shows its editor and the
// preview and no details, the trail names the screen over the type, and the
// panel's arrow and CloseTrailTo come back to the details (task 95, task 96,
// task 101).
func TestScreens_EntriesOpenTheirScreenAndBackReturnsToTheDetails(t *testing.T) {
	url, api := newServer(t)
	id := createTypeWithDescription(t, api, "Gauge", "")
	f := mount(t, url, api)
	f.run()

	screens := []struct {
		screen typeScreen
		marker string
	}{
		{screenHTML, `data-type-code-read="html"`},
		{screenScript, `data-type-code-read="script"`},
		{screenInputPorts, `data-type-port-add-open="1"`}, // the "+" that opens a port
		{screenInputData, `data-type-screen="input_data"`},
	}
	for _, s := range screens {
		openDetails(t, f, id)
		f.l.enterScreen(f.l.compoCtx, s.screen)
		f.run()
		if f.l.screen != s.screen {
			t.Fatalf("entering %q left %q", s.screen, f.l.screen)
		}
		html := app.HTMLString(f.l.Render())
		if !strings.Contains(html, `data-type-screen="`+string(s.screen)+`"`) {
			t.Errorf("the %q screen is not drawn: %s", s.screen, html)
		}
		if !strings.Contains(html, s.marker) {
			t.Errorf("the %q screen lacks its editor %q: %s", s.screen, s.marker, html)
		}
		if !strings.Contains(html, `data-type-preview="1"`) {
			t.Errorf("the %q screen has no preview", s.screen)
		}
		if !strings.Contains(html, `role="listbox"`) {
			t.Errorf("the %q screen hides the list beside it", s.screen)
		}
		if strings.Contains(html, `data-type-details="1"`) {
			t.Errorf("the details are drawn beside the %q screen", s.screen)
		}
		if got := f.l.Trail(); len(got) != 3 || got[1] != "Gauge" || got[2] != screenName(s.screen) {
			t.Errorf("the trail on the %q screen: %v; want the type and the screen", s.screen, got)
		}
		if title := "Back to the details"; !strings.Contains(html, title) {
			t.Errorf("the %q screen's arrow does not go back to the details: %s", s.screen, html)
		}

		f.l.closeScreen()
		f.run()
		if f.l.screen != screenDetails {
			t.Errorf("the arrow left %q, want the details", f.l.screen)
		}
	}
}

// TestScreens_ATypeAlwaysOpensOnItsDetails: a screen left open is remembered
// while the editor lives — the saved states and back return to it — and the
// next open from the list shows the details again (task 95).
func TestScreens_ATypeAlwaysOpensOnItsDetails(t *testing.T) {
	url, api := newServer(t)
	id := createTypeWithDescription(t, api, "Gauge", "")
	f := mount(t, url, api)
	f.run()
	openDetails(t, f, id)
	f.l.enterScreen(f.l.compoCtx, screenHTML)
	f.run()

	f.l.openHistory()
	f.l.closeHistory()
	f.run()
	if f.l.screen != screenHTML {
		t.Errorf("the history and back left the screen %q, want the HTML screen kept", f.l.screen)
	}

	f.l.closeType()
	f.run()
	f.l.openType(f.l.compoCtx, id)
	f.run()
	if f.l.screen != screenDetails {
		t.Errorf("the type opened on %q, want its details", f.l.screen)
	}
}

// TestDetails_DeleteIsTheDangerBlockAtTheBottom: Delete is the danger block
// below every field, a trash icon as the picker's, and the confirmation asks
// for the type's name under it (task 95, task 101).
func TestDetails_DeleteIsTheDangerBlockAtTheBottom(t *testing.T) {
	url, api := newServer(t)
	id := createTypeWithDescription(t, api, "Gauge", "Shows a dial")
	f := mount(t, url, api)
	f.run()
	openDetails(t, f, id)

	html := app.HTMLString(f.l.Render())
	dangerAt := strings.Index(html, `data-type-danger="1"`)
	sizeAt := strings.Index(html, `data-type-size-row`)
	if dangerAt < 0 || sizeAt < 0 || dangerAt < sizeAt {
		t.Errorf("Delete is not the block below the fields (danger %d, size %d): %s", dangerAt, sizeAt, html)
	}
	for _, want := range []string{
		"Delete this Widget type", `data-type-delete="1"`,
		`data-icon="trash"`, `aria-label="Delete the Widget type"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the danger block lacks %q: %s", want, html)
		}
	}
	if strings.Contains(html, ">Delete<") {
		t.Errorf("Delete still carries its word instead of the icon: %s", html)
	}

	f.l.startDelete(f.l.compoCtx)
	f.run()
	html = app.HTMLString(f.l.Render())
	for _, want := range []string{`data-delete-input`, `data-delete-confirm`, `data-delete-question`} {
		if !strings.Contains(html, want) {
			t.Errorf("the confirmation lacks %q: %s", want, html)
		}
	}
}

// TestDetails_DeleteConfirmFollowsARenamedType: a type renamed elsewhere while
// the confirmation is open updates the question and the name it asks to type,
// so the deletion stays possible (task 102).
func TestDetails_DeleteConfirmFollowsARenamedType(t *testing.T) {
	f, id := selected(t)
	f.run()
	f.l.startDelete(f.l.compoCtx)
	f.run()
	if !f.l.confirm.Open || f.l.confirm.Name != "Gauge" {
		t.Fatalf("the confirmation: open %v, name %q", f.l.confirm.Open, f.l.confirm.Name)
	}

	wt := f.widgetType(id)
	if _, err := f.api.UpdateWidgetType(context.Background(), id, apiv0.UpdateWidgetTypeRequest{
		Name: "Dial", HtmlTemplate: wt.HtmlTemplate, Script: wt.Script, ScriptLanguage: wt.ScriptLanguage,
		DefaultWidth: wt.DefaultWidth, DefaultHeight: wt.DefaultHeight, InputPorts: wt.InputPorts, Version: wt.Version,
	}); err != nil {
		t.Fatal(err)
	}
	f.l.loadList(f.l.compoCtx)
	f.run()

	f.l.renderConfirm()
	if f.l.confirm.Name != "Dial" || !strings.Contains(f.l.confirm.Title, "Dial") {
		t.Fatalf("the confirmation did not follow the rename: %+v", f.l.confirm)
	}
	f.l.confirm.Value = "Dial"
	f.l.commitDelete(f.l.compoCtx)
	f.run()
	f.noToasts()

	f.l.loadList(f.l.compoCtx)
	f.run()
	if got := f.typeNames(); len(got) != 0 {
		t.Errorf("the type was not deleted: %v", got)
	}
}
