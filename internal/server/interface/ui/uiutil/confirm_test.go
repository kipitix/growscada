package uiutil

import (
	"strings"
	"testing"

	"github.com/maxence-charriere/go-app/v11/pkg/app"
)

// TestConfirm_ModalWindow: a confirmation is a modal window over the page — the
// question, the longer text, the field a destructive action asks the name in,
// and the Confirm and Cancel buttons — and nothing at all while it is closed
// (task 101).
func TestConfirm_ModalWindow(t *testing.T) {
	closed := (&Confirm{}).Render()
	if html := app.HTMLString(closed); strings.Contains(html, `data-confirm-dialog`) {
		t.Errorf("a closed confirmation draws a window: %s", html)
	}

	open := (&Confirm{
		Open:    true,
		Danger:  true,
		Label:   "Delete",
		Title:   `Delete the label "Ready"?`,
		Message: "It is removed from 2 saved states.",
		Name:    "Ready",
		Value:   "Rea",
		Error:   "The name does not match",
	}).Render()
	html := app.HTMLString(open)
	for _, want := range []string{
		`data-confirm-backdrop="1"`,
		`data-confirm-dialog="1"`,
		`role="dialog"`,
		`data-confirm-title="1"`,
		"Delete the label",
		`data-confirm-message="1"`,
		"It is removed from 2 saved states.",
		`data-delete-hint="1"`,
		`data-delete-input="1"`,
		"Rea",
		`data-delete-error="1"`,
		`data-confirm-ok="1"`,
		`data-confirm-cancel="1"`,
		`data-delete-confirm="1"`,
		`data-delete-cancel="1"`,
		">Delete<",
		">Cancel<",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the window lacks %q: %s", want, html)
		}
	}
	if !strings.Contains(html, "color:var(--error)") {
		t.Errorf("a destructive confirmation is not red: %s", html)
	}

	plain := app.HTMLString((&Confirm{Open: true, Forward: true, Label: "Deploy", Title: "Deploy it?"}).Render())
	if strings.Contains(plain, `data-delete-input`) {
		t.Errorf("a confirmation without a name draws a field: %s", plain)
	}
	if !strings.Contains(plain, "background:var(--accent-bg)") {
		t.Errorf("a forward confirmation is not blue: %s", plain)
	}
}
