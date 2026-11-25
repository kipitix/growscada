package uiutil

import (
	"strings"
	"testing"

	"github.com/maxence-charriere/go-app/v11/pkg/app"
)

// TestButton_OneMetricAndThePalette: every action shares the height and the type
// size, and the palette tells an addition from the way forward and from a way
// back (task 101; ADR 0027).
func TestButton_OneMetricAndThePalette(t *testing.T) {
	layouts := []ButtonLayout{ButtonPage, ButtonBar, ButtonSmall, ButtonRow}
	for _, layout := range layouts {
		html := app.HTMLString(Button("Do", "", true, "Do it", layout, func(app.Context, app.Event) {}))
		for _, want := range []string{"data-gs-button", "min-height:30px", "font-size:12px"} {
			if !strings.Contains(html, want) {
				t.Errorf("the %q button lacks %q: %s", layout, want, html)
			}
		}
	}

	cases := map[string]string{
		"ok":     "var(--ok)",
		"accent": "var(--accent)",
		"error":  "var(--error)",
		"ghost":  "var(--text-muted)",
	}
	for kind, colour := range cases {
		html := app.HTMLString(Button("Do", kind, true, "Do it", ButtonPage, func(app.Context, app.Event) {}))
		if !strings.Contains(html, "color:"+colour) {
			t.Errorf("the %q button is not painted %q: %s", kind, colour, html)
		}
	}
}

func TestButtonWithContent_OneMetricAndThePalette(t *testing.T) {
	html := app.HTMLString(ButtonWithContent(app.Text("Journal row"), "accent", true,
		"Jump to the entry", ButtonRow, func(app.Context, app.Event) {}))
	for _, want := range []string{"data-gs-button", "min-height:30px", "font-size:12px", "color:var(--accent)"} {
		if !strings.Contains(html, want) {
			t.Errorf("the content button lacks %q: %s", want, html)
		}
	}
}
