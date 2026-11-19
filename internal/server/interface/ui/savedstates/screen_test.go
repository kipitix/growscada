package savedstates

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
)

// at is a moment in the browser's own zone, so the row's time is the one the
// test states whatever the machine's zone is.
func at(day, hour int) time.Time {
	return time.Date(2026, 11, day, hour, 4, 0, 0, time.Local)
}

// TestScreen_RowsAndActions: a row carries the time, the name, the author and
// the Load action (task 84, task 85_7).
func TestScreen_RowsAndActions(t *testing.T) {
	s := New()
	s.Loaded = true
	s.Rows = []Row{
		{Number: 2, Title: "Second save", Author: "Ada", SavedAt: at(13, 21)},
		{Number: 1, Title: "First save", Author: "Bob", SavedAt: at(12, 10)},
	}
	html := app.HTMLString(s.Render())

	for _, want := range []string{
		`data-history-screen`,
		`data-history-list`,
		`data-draft-state-row`,
		`data-save-title`,
		`data-saved-state-row="2"`,
		`data-saved-state-time="2"`,
		"13.11.2026 21:04",
		"Second save",
		"Ada",
		`data-saved-state-row="1"`,
		"First save",
		"Bob",
		`data-icon="load"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the screen does not hold %q: %s", want, html)
		}
	}
	// A saved state is loaded, never published: the Release is gone from the
	// model (task 85_7).
	for _, unwant := range []string{`data-saved-state-release`, "Make Release", ">Released<"} {
		if strings.Contains(html, unwant) {
			t.Errorf("the screen still shows %q: %s", unwant, html)
		}
	}
}

// TestScreen_LoadingAndEmpty: the list says what it waits for, and that a Draft
// has nothing saved, instead of showing no row at all (task 84).
func TestScreen_LoadingAndEmpty(t *testing.T) {
	s := New()
	if html := app.HTMLString(s.Render()); !strings.Contains(html, "Loading saved states…") {
		t.Errorf("the screen before its first answer: %s", html)
	}
	s.Loaded = true
	if html := app.HTMLString(s.Render()); !strings.Contains(html, "Nothing has been saved yet.") {
		t.Errorf("the screen of a Draft never saved: %s", html)
	}
}

// TestScreen_RenameInPlace: the name is edited in place, with a tick that saves
// it and a cross that drops it, and a load in flight disables every Load
// (task 84).
func TestScreen_RenameInPlace(t *testing.T) {
	s := New()
	s.Loaded = true
	s.Rows = []Row{{Number: 1, Title: "First save", Author: "Ada", SavedAt: at(12, 10)}}
	s.renaming, s.renameText = 1, "Renamed"
	html := app.HTMLString(s.Render())
	for _, want := range []string{
		`data-saved-state-rename="1"`,
		`aria-label="Save the name"`,
		`aria-label="Drop the new name"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the editor of the name does not hold %q: %s", want, html)
		}
	}

	s.renaming = 0
	s.Loading = true
	html = app.HTMLString(s.Render())
	if !strings.Contains(html, `disabled`) || !strings.Contains(html, "Replace the Draft with this saved state") {
		t.Errorf("a load in flight leaves Load enabled: %s", html)
	}
}

// TestScreen_HasTheSaveFormAndNoBack: the screen names its title and holds the
// form that names a new saved state; the way back is the panel's single arrow,
// so the screen draws none of its own (task 91).
func TestScreen_HasTheSaveFormAndNoBack(t *testing.T) {
	s := New()
	s.Loaded = true
	s.CanSave = true
	s.StartNew("A new name")
	html := app.HTMLString(s.Render())
	for _, want := range []string{
		"Saved states",
		`data-draft-state-row`,
		`data-save-title`,
		"A new name",
		`data-save-confirm`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the screen's own header lacks %q: %s", want, html)
		}
	}
	if strings.Contains(html, `aria-label="Back to the Draft"`) {
		t.Errorf("the screen draws a second way back: %s", html)
	}
}

// TestScreen_LabelsChipsAndMenu: a saved state shows a colored chip per label
// and a "+ label" control that opens the menu of every label, the ones it
// carries marked (task 85_3; ADR 0025).
func TestScreen_LabelsChipsAndMenu(t *testing.T) {
	marked := apiv0.LabelResponse{ID: uuid.New(), Name: "ready_for_deploy", Color: "#22c55e"}
	other := apiv0.LabelResponse{ID: uuid.New(), Name: "ready_for_import"}
	s := New()
	s.Loaded = true
	s.AllLabels = []apiv0.LabelResponse{marked, other}
	s.Rows = []Row{{Number: 1, Title: "First save", Author: "Ada", SavedAt: at(12, 10),
		Labels: []apiv0.LabelResponse{marked}}}

	html := app.HTMLString(s.Render())
	for _, want := range []string{
		`data-label-chip="#22c55e"`,
		`data-label-id="` + marked.ID.String() + `"`,
		"ready_for_deploy",
		`data-label-add="1"`,
		`data-icon="label"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the labels of the row do not hold %q: %s", want, html)
		}
	}
	if strings.Contains(html, "data-label-menu") {
		t.Errorf("the menu is open before the control is clicked: %s", html)
	}

	s.labelMenu = 1
	html = app.HTMLString(s.Render())
	for _, want := range []string{
		`data-label-menu="1"`,
		`data-label-option="` + marked.ID.String() + `"`,
		`data-label-checked`,
		`data-label-option="` + other.ID.String() + `"`,
		"ready_for_import",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the menu does not hold %q: %s", want, html)
		}
	}
}

// TestScreen_LabelMenuWithNoLabels: an Organization without labels says so in
// the menu and offers the Labels page (task 85_3).
func TestScreen_LabelMenuWithNoLabels(t *testing.T) {
	s := New()
	s.Loaded = true
	s.Rows = []Row{{Number: 1, Title: "First save", SavedAt: at(12, 10)}}
	s.labelMenu = 1
	html := app.HTMLString(s.Render())
	for _, want := range []string{`data-label-menu="1"`, "No labels yet", `aria-label="Open the Labels page"`} {
		if !strings.Contains(html, want) {
			t.Errorf("the empty menu does not hold %q: %s", want, html)
		}
	}
}

// TestScreen_SaveNeedsTheUserName: the Save on the Draft row is enabled only
// when the user name page has given an author — the form has no author field —
// and the row says where to set it rather than offering a Save the mode would
// refuse. A load or a Deploy in flight waits too (task 90; task 91).
func TestScreen_SaveNeedsTheUserName(t *testing.T) {
	s := New()
	s.Loaded = true
	s.CanSave = true
	s.StartNew("A new name")

	if s.canSave() {
		t.Error("the Save is enabled without the author a Save signs with")
	}
	html := app.HTMLString(s.Render())
	for _, want := range []string{`data-save-author-hint`, "Misc → User name"} {
		if !strings.Contains(html, want) {
			t.Errorf("the row does not say where the user name is set (%q): %s", want, html)
		}
	}

	s.Author = "Ada"
	if !s.canSave() {
		t.Error("the Save is disabled with an author, a name and changes")
	}
	if html := app.HTMLString(s.Render()); strings.Contains(html, `data-save-author-hint`) {
		t.Errorf("the row still asks for the user name: %s", html)
	}

	s.Busy = true
	if s.canSave() {
		t.Error("the Save is enabled while a load or a Deploy writes the Draft")
	}
	if html := app.HTMLString(s.Render()); !strings.Contains(html, "Wait for the load or the Deploy to finish") {
		t.Errorf("the row does not say why the Save waits: %s", html)
	}

	s.Busy, s.CanSave = false, false
	if html := app.HTMLString(s.Render()); !strings.Contains(html, "Nothing to save since the last save") {
		t.Errorf("a clean Draft does not say there is nothing to save: %s", html)
	}
}

// TestScreen_Reset: closing the screen drops the name being edited and the
// open labels menu (task 84, task 85_3).
func TestScreen_Reset(t *testing.T) {
	s := New()
	s.renaming, s.renameText, s.labelMenu = 2, "New name", 3
	s.Reset()
	if s.renaming != 0 || s.renameText != "" || s.labelMenu != 0 {
		t.Errorf("the screen kept its own state: %d %q %d", s.renaming, s.renameText, s.labelMenu)
	}
}

// TestScreen_RenameByClickAndBlur: a click on the name opens its editor, its
// blur saves the name, and the pencil beside the name is a quiet mark (task
// 101).
func TestScreen_RenameByClickAndBlur(t *testing.T) {
	renamed := 0
	s := New()
	s.Loaded = true
	s.Rows = []Row{{Number: 1, Title: "First save", Author: "Ada", SavedAt: at(12, 10)}}
	s.OnRename = func(ctx app.Context, number int, title string) { renamed = number }

	html := app.HTMLString(s.Render())
	if !strings.Contains(html, `title="Click to rename"`) {
		t.Errorf("the name does not say it opens on a click: %s", html)
	}
	if !strings.Contains(html, `aria-label="Rename the saved state"`) ||
		!strings.Contains(html, "var(--text-muted)") {
		t.Errorf("the pencil of the name is not the quiet mark: %s", html)
	}

	s.startRename(s.Rows[0])
	if s.renaming != 1 || s.renameText != "First save" {
		t.Fatalf("the click left renaming %d %q", s.renaming, s.renameText)
	}
	s.renameText = "Renamed"
	s.commitRename(app.Context{}, s.Rows[0])
	if renamed != 1 || s.renaming != 0 {
		t.Errorf("the blur sent %d renames and left renaming %d", renamed, s.renaming)
	}

	s.startRename(s.Rows[0])
	s.renameText = "First save"
	s.commitRename(app.Context{}, s.Rows[0])
	if renamed != 1 {
		t.Errorf("an unchanged name sent a rename (%d)", renamed)
	}
}
