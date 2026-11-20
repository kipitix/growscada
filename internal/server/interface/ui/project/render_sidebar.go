package project

import (
	"fmt"

	"github.com/maxence-charriere/go-app/v11/pkg/app"
)

// ── Right column: the WidgetTypes and the properties ──────────────────────────

// renderSidebar is the right column of the scenes screen (task 101): the
// palette of WidgetTypes above, the properties of what is selected below. One
// column, two halves: a type is dragged out of the upper one onto the canvas
// and the Widget it made is edited in the lower one, without the column
// moving. The divider between them states where the palette ends; the column's
// width is the person's, dragged by the divider on its left.
func (p *Project) renderSidebar() app.UI {
	return app.Div().
		Attr("data-project-sidebar", "true").
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("width", fmt.Sprintf("%dpx", p.propertiesWidth)).
		Style("flex-shrink", "0").
		Style("min-height", "0").
		Body(
			p.renderWidgetTypePanel(),
			app.Div().
				Attr("data-sidebar-divider", "true").
				Style("height", "1px").
				Style("flex-shrink", "0").
				Style("background", "var(--border)"),
			p.renderPropertiesPanel(),
		)
}
