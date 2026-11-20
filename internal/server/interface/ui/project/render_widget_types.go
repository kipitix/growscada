package project

import (
	"fmt"

	"github.com/google/uuid"

	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// ── The page of Widget Types (task 101) ─────────────────────────────────────
//
// The palette is a page of the Scene now, not the upper half of a column that
// stood beside the canvas: the types of the saved states the Project imports,
// grouped by their Library, each with its thumbnail and a green "+" that hands
// the type to the canvas. A page cannot be dragged from, so the press arms a
// placement and the canvas opens: the next click puts the Widget down there,
// which a touch screen can do too (a touch never starts a browser drag).

// widgetTypeCardWidth is the width of a type's card on the page. Its thumbnail
// is scaled from the type's own default size to what the card leaves.
const widgetTypeCardWidth = 200

// widgetTypeThumbWidth is what a thumbnail may be wide on the card, its
// padding taken out.
const widgetTypeThumbWidth = widgetTypeCardWidth - 16

func (p *Project) renderWidgetTypesPage() app.UI {
	body := []app.UI{
		scenePageHead("Widget Types"),
		app.Div().
			Style("font-size", "12px").
			Style("color", "var(--text-muted)").
			Style("margin-bottom", "10px").
			Text("Press + on a type: the canvas opens, and the next click places the Widget there. Esc cancels."),
	}
	if len(p.widgetTypes) == 0 {
		body = append(body, app.Div().
			Attr("data-widget-types-empty", "1").
			Style("font-size", "13px").
			Style("color", "var(--text-muted)").
			Text("No widget types: import a saved state of a library on the Imports page."))
		return scenePageBody("data-widget-types-page", body...)
	}

	// The types come grouped by library: one block of cards per Library.
	type group struct {
		library uuid.UUID
		cards   []app.UI
	}
	groups := make([]*group, 0, 2)
	for _, wt := range p.widgetTypes {
		if len(groups) == 0 || groups[len(groups)-1].library != wt.LibraryID {
			groups = append(groups, &group{library: wt.LibraryID})
		}
		groups[len(groups)-1].cards = append(groups[len(groups)-1].cards, p.renderWidgetTypeCard(wt))
	}
	for _, g := range groups {
		body = append(body, app.Div().
			Attr("data-widget-type-group", g.library.String()).
			Style("margin-bottom", "14px").
			Body(
				app.Div().
					Style("font-size", "11px").
					Style("font-weight", "600").
					Style("color", "var(--text-muted)").
					Style("margin", "0 0 6px 0").
					Text(p.libraryName(g.library)),
				app.Div().
					Style("display", "flex").
					Style("flex-wrap", "wrap").
					Style("gap", "12px").
					Style("align-items", "flex-start").
					Body(g.cards...),
			))
	}
	return scenePageBody("data-widget-types-page", body...)
}

// renderWidgetTypeCard is one WidgetType of the palette: its thumbnail, its
// name, its default size and the green "+" that arms its placement.
func (p *Project) renderWidgetTypeCard(wt apiv0.WidgetTypeCopyResponse) app.UI {
	id := wt.ID
	defaultW, defaultH := wt.DefaultWidth, wt.DefaultHeight
	if defaultW <= 0 {
		defaultW = 120
	}
	if defaultH <= 0 {
		defaultH = 60
	}
	scale := float64(widgetTypeThumbWidth) / float64(defaultW)
	thumbW, thumbH := widgetTypeThumbWidth, int(float64(defaultH)*scale)
	const maxThumbH = 120
	if thumbH > maxThumbH {
		thumbH = maxThumbH
		scale = float64(thumbH) / float64(defaultH)
		thumbW = int(float64(defaultW) * scale)
	}
	if thumbW < 50 {
		thumbW = 50
	}

	var preview app.UI
	if wt.HtmlTemplate != "" {
		preview = app.Div().
			Style("width", fmt.Sprintf("%dpx", thumbW)).
			Style("height", fmt.Sprintf("%dpx", thumbH)).
			Style("overflow", "hidden").
			Style("border-radius", "3px").
			Style("flex-shrink", "0").
			Body(&widgetThumbnailFrame{
				ID:      "wt-thumb-" + id.String(),
				Srcdoc:  uiutil.BuildSrcdoc(wt.HtmlTemplate, wt.Script, uiutil.PreviewInputs(nil, wt.InputPorts), wt.InputPorts, uiutil.IframeBgColor()),
				NativeW: defaultW,
				NativeH: defaultH,
				Scale:   scale,
			})
	} else {
		preview = app.Div().
			Style("width", fmt.Sprintf("%dpx", thumbW)).
			Style("height", fmt.Sprintf("%dpx", thumbH)).
			Style("border", "1px dashed var(--border-input)").
			Style("border-radius", "3px").
			Style("display", "flex").
			Style("align-items", "center").
			Style("justify-content", "center").
			Style("flex-shrink", "0").
			Body(app.Span().
				Style("font-size", "10px").
				Style("color", "var(--text-muted)").
				Text("no HTML"))
	}

	return app.Div().
		Attr("data-widget-type-card", id.String()).
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("gap", "6px").
		Style("width", fmt.Sprintf("%dpx", widgetTypeCardWidth)).
		Style("padding", "8px").
		Style("box-sizing", "border-box").
		Style("border", "1px solid var(--border-input)").
		Style("border-radius", "4px").
		Style("background", "var(--bg-hover)").
		Body(
			preview,
			app.Div().
				Style("display", "flex").
				Style("align-items", "center").
				Style("gap", "6px").
				Body(
					app.Div().
						Style("display", "flex").
						Style("flex-direction", "column").
						Style("gap", "2px").
						Style("flex", "1").
						Style("min-width", "0").
						Body(
							app.Span().
								Style("font-size", "12px").
								Style("font-weight", "600").
								Style("color", "var(--text)").
								Style("white-space", "nowrap").
								Style("overflow", "hidden").
								Style("text-overflow", "ellipsis").
								Text(wt.Name),
							app.Span().
								Style("font-size", "11px").
								Style("color", "var(--text-muted)").
								Text(fmt.Sprintf("%d × %d", defaultW, defaultH)),
						),
					uiutil.IconButton(uiutil.IconPlus(), "ok", true,
						"Place "+wt.Name+" on the scene", uiutil.ButtonRow,
						func(ctx app.Context, _ app.Event) { p.startPlacingWidget(ctx, id) },
						app.EventScope("place-type/"+id.String())).
						Attr("data-widget-type-place", "1"),
				),
		)
}
