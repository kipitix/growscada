package project

import (
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// renderEditField is a labelled field edited in place, as the cards of an
// Environment and of a Device draw it: the green tick — shown while the text
// differs from the server's — saves the field, and the field's own blur and
// Enter do the same (ADR 0027).
func (p *Project) renderEditField(label string, dirty bool, field app.UI, scope, tickAttr string, save func(app.Context)) app.UI {
	labelRow := []app.UI{
		app.Label().Style("font-size", "12px").Style("color", "var(--text-2)").Text(label),
	}
	if dirty {
		labelRow = append(labelRow,
			uiutil.IconButton(uiutil.IconCheck(), "ok", true, "Save the "+label, uiutil.ButtonPage,
				func(ctx app.Context, _ app.Event) { save(ctx) }, app.EventScope(scope)).
				Attr(tickAttr, "1"))
	}
	return app.Div().
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("gap", "4px").
		Body(
			app.Div().
				Style("display", "flex").
				Style("align-items", "center").
				Style("gap", "6px").
				Body(labelRow...),
			field,
		)
}
