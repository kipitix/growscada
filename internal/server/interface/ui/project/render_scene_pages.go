package project

import (
	"fmt"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// ── The pages of a Scene (task 101) ──────────────────────────────────────────
//
// The Scenes list stays on the left of a desktop screen, as the list of
// WidgetTypes stays in the Library, and what is left is the Scene: two pages —
// Details and Canvas — and, beside the canvas, the Widget Types and Properties
// panes a desktop screen may show at the same time. A phone shows the list or
// one page, never both (styles.go).

// scenePageHead is the heading of a page of a Scene: the tab and the
// navigation line name it too, but a page read on its own says what it is.
func scenePageHead(title string) app.UI {
	return app.H3().
		Attr("data-scene-page-title", title).
		Style("margin", "0 0 10px 0").
		Style("font-size", "13px").
		Style("font-weight", "600").
		Style("color", "var(--text)").
		Style("text-transform", "uppercase").
		Style("letter-spacing", "0.5px").
		Text(title)
}

// scenePageBody is the scrolling column a page of a Scene is drawn in.
func scenePageBody(attr string, body ...app.UI) app.UI {
	return scenePageBodyPadded(attr, "12px 16px", body...)
}

// scenePageBodyPadded is scenePageBody with its own padding: a pane beside the
// canvas takes less of it than a page of its own.
func scenePageBodyPadded(attr, padding string, body ...app.UI) app.UI {
	return app.Div().
		Attr(attr, "true").
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("flex", "1").
		Style("min-width", "0").
		Style("min-height", "0").
		Style("overflow-y", "auto").
		Style("box-sizing", "border-box").
		Style("padding", padding).
		Style("font-size", "13px").
		Body(body...)
}

// renderSceneWorkspace is the right half of the Scenes page: the page of the
// Scene opened, or the quiet note of a desktop screen without one. A phone
// hides it while the list is shown (task 101).
func (p *Project) renderSceneWorkspace() app.UI {
	if p.selectedSceneID == uuid.Nil {
		return app.Div().
			Attr("data-scene-workspace", "true").
			Attr("data-scene-empty", "1").
			Style("align-items", "center").
			Style("justify-content", "center").
			Style("color", "var(--text-muted)").
			Style("font-size", "14px").
			Body(app.Text("Select a scene to edit it."))
	}
	return app.Div().
		Attr("data-scene-workspace", "true").
		Attr("data-scene-page", string(p.sceneShown())).
		Body(p.renderSceneScreen())
}

// renderSceneScreen draws the page of the Scene shown (task 101).
func (p *Project) renderSceneScreen() app.UI {
	switch p.sceneShown() {
	case sceneCanvas:
		return p.renderCanvasPage()
	case sceneWidgetTypes:
		return p.renderWidgetTypesPage()
	case sceneProperties:
		return p.renderPropertiesPage()
	}
	return p.renderSceneDetails()
}

// renderSceneTabs is the four pages of the Scene as one row of icon toggles
// (task 101), as the Library's header carries the screens of a WidgetType. A
// phone lights the page shown; a desktop screen lights Details or Canvas as the
// workspace, and Widget Types and Properties while their panes are open. The
// tabs stand while the Scenes are shown (task 105), and none is lit while no
// Scene is open.
func (p *Project) renderSceneTabs() app.UI {
	open := p.selectedSceneID != uuid.Nil
	busy := p.deploying || p.loadingSavedState != 0
	shown := p.screen == screenScenes && open
	tabs := []struct {
		page  scenePage
		icon  app.UI
		title string
	}{
		{sceneDetails, uiutil.IconDetails(), "Details"},
		{sceneCanvas, uiutil.IconCanvas(), "Canvas"},
		{sceneWidgetTypes, uiutil.IconPalette(), "Widget Types"},
		{sceneProperties, uiutil.IconSceneProperties(), "Properties"},
	}
	body := make([]app.UI, 0, len(tabs))
	for _, tab := range tabs {
		page := tab.page
		active := false
		if shown {
			switch page {
			case sceneWidgetTypes, sceneProperties:
				if p.compact {
					active = p.sceneShown() == page
				} else {
					active = p.sceneShown() == sceneCanvas && p.paneShown(page)
				}
			default:
				active = p.sceneShown() == page
			}
		}
		kind := ""
		if active {
			kind = "accent"
		}
		body = append(body, uiutil.IconButton(tab.icon, kind, open && !busy,
			tab.title, uiutil.ButtonBar,
			func(ctx app.Context, _ app.Event) { p.openSceneTab(ctx, page) },
			app.EventScope("scene-tab/"+string(page))).
			Attr("data-scene-tab", string(page)).
			Attr("aria-pressed", uiutil.BoolAttr(active)))
	}
	return app.Div().
		Attr("data-scene-tabs", "1").
		Body(body...)
}

// ── Details ──────────────────────────────────────────────────────────────────

// renderSceneDetails is the hub of the Scene (task 101): its name edited in
// place, its size and the Widgets it holds, a preview of the Scene as it is
// drawn — the background and the Widgets in their places — and Delete below a
// line of its own. The size and the background are edited in the Properties
// pane, so no field of the hub repeats them.
func (p *Project) renderSceneDetails() app.UI {
	sc, ok := p.findScene(p.selectedSceneID)
	if !ok {
		return scenePageBody("data-scene-details-page")
	}
	fact := func(label string, attr string, value string) app.UI {
		return app.Div().
			Attr("data-scene-fact", label).
			Style("display", "flex").
			Style("align-items", "baseline").
			Style("gap", "10px").
			Style("margin-bottom", "6px").
			Body(
				app.Span().
					Style("min-width", "84px").
					Style("color", "var(--text-3)").
					Text(label),
				app.Span().Attr(attr, "1").Text(value),
			)
	}
	count := fmt.Sprintf("%d", len(p.widgets))
	if p.widgets == nil && p.widgetsReloader.Loading() {
		count = "…"
	}
	preview := []app.UI{
		app.Div().
			Style("font-size", "10px").
			Style("font-weight", "700").
			Style("color", "var(--text-3)").
			Style("letter-spacing", "0.6px").
			Style("text-transform", "uppercase").
			Style("margin-bottom", "6px").
			Text("Preview"),
		&scenePreviewPane{
			Width:  sc.Width,
			Height: sc.Height,
			Layers: p.scenePreviewLayers(sc),
		},
	}
	if p.widgetsLoading() {
		preview = append(preview, app.Div().
			Style("margin-top", "6px").
			Style("font-size", "12px").
			Style("color", "var(--text-muted)").
			Text("Loading widgets…"))
	}
	return scenePageBody("data-scene-details-page",
		p.renderSceneDetailName(sc),
		app.Div().
			Style("margin", "14px 0 16px 0").
			Body(
				fact("Size", "data-scene-detail-size", fmt.Sprintf("%d × %d", sc.Width, sc.Height)),
				fact("Widgets", "data-scene-detail-widgets", count),
			),
		app.Div().Style("margin-bottom", "16px").Body(preview...),
		app.Div().
			Style("margin-bottom", "16px").
			Body(
				app.Div().
					Style("font-size", "12px").
					Style("color", "var(--text-muted)").
					Style("margin-bottom", "8px").
					Text("The size and the background HTML are edited in Properties."),
				uiutil.Button("Properties", "", true,
					"Edit the size and the background of the scene", uiutil.ButtonPage,
					func(ctx app.Context, _ app.Event) {
						p.openSceneTab(ctx, sceneProperties)
					}),
			),
		p.renderSceneDanger(sc),
	)
}

// renderSceneDetailName is the name of the Scene, edited in place with the
// pencil, the green tick and the grey cross, as the name of a WidgetType is on
// its details (task 101).
func (p *Project) renderSceneDetailName(sc apiv0.SceneResponse) app.UI {
	scope := app.EventScope("scene-detail-name/" + sc.ID.String())
	if p.detailNameEditing {
		return app.Div().
			Attr("data-scene-name-row", "1").
			OnMouseDown(func(ctx app.Context, e app.Event) {
				// The tick keeps the field from blurring before its press.
				e.PreventDefault()
			}).
			Style("display", "flex").
			Style("align-items", "center").
			Style("gap", "6px").
			Body(
				app.Input().
					Attr("data-scene-detail-name", "1").
					Type("text").
					Value(p.detailNameValue).
					Placeholder("Scene name").
					AutoFocus(true).
					Style("flex", "1").
					Style("min-width", "0").
					Style("box-sizing", "border-box").
					Style("padding", "5px 7px").
					Style("font-size", "16px").
					Style("border", "1px solid var(--accent)").
					Style("border-radius", "4px").
					Style("background", "var(--input-bg)").
					Style("color", "var(--text)").
					OnInput(func(ctx app.Context, _ app.Event) {
						p.detailNameValue = ctx.JSSrc().Get("value").String()
					}, scope).
					OnBlur(func(ctx app.Context, _ app.Event) {
						p.commitDetailName(ctx)
					}, scope).
					OnKeyDown(func(ctx app.Context, e app.Event) {
						switch e.Get("key").String() {
						case "Enter":
							p.commitDetailName(ctx)
						case "Escape":
							p.cancelDetailName()
							ctx.Update()
						}
					}, scope),
				uiutil.IconButton(uiutil.IconCheck(), "ok", true,
					"Save the name", uiutil.ButtonPage,
					func(ctx app.Context, _ app.Event) { p.commitDetailName(ctx) }, scope).
					Attr("data-scene-detail-name-ok", "1"),
				uiutil.IconButton(uiutil.IconClose(), "", true,
					"Discard the change", uiutil.ButtonPage,
					func(ctx app.Context, _ app.Event) {
						p.cancelDetailName()
						ctx.Update()
					}, scope).
					Attr("data-scene-detail-name-cancel", "1"),
			)
	}
	return app.Div().
		Attr("data-scene-name-row", "1").
		Style("display", "flex").
		Style("align-items", "center").
		Style("gap", "8px").
		Body(
			app.H2().
				Attr("data-scene-detail-title", "1").
				Style("margin", "0").
				Style("font-size", "18px").
				Style("font-weight", "600").
				Style("overflow", "hidden").
				Style("text-overflow", "ellipsis").
				Style("white-space", "nowrap").
				Text(sc.Name),
			uiutil.IconButton(uiutil.IconPencil(), "ghost", true,
				"Change the name", uiutil.ButtonPage,
				func(ctx app.Context, _ app.Event) {
					p.startDetailName(sc.ID)
					ctx.Update()
				}).
				Attr("data-scene-name-edit", "1"),
		)
}

// renderSceneDanger is Delete, set apart from the facts by a line, as the
// details of a WidgetType carry theirs: a line, a trash icon and the
// confirmation that asks for the Scene's name (task 101).
func (p *Project) renderSceneDanger(sc apiv0.SceneResponse) app.UI {
	return app.Div().
		Attr("data-scene-danger", "1").
		Body(
			app.Div().
				Attr("data-scene-danger-line", "1").
				Style("padding-top", "12px").
				Style("border-top", "1px solid var(--border)").
				Style("font-size", "12px").
				Style("color", "var(--text-muted)").
				Style("margin-bottom", "8px").
				Text("Delete this Scene"),
			uiutil.DeleteIconButton("Delete the Scene", true,
				func(ctx app.Context, _ app.Event) {
					p.confirmDeleteScene(ctx, sc.ID, sc.Name)
				}).
				Attr("data-scene-delete", "1"),
		)
}

// ── Canvas ──────────────────────────────────────────────────────────────────

// renderCanvasPage is the working surface of the Scene (task 101): the canvas,
// the notice of a WidgetType armed to be placed on it, and on a desktop screen
// the Widget Types and Properties panes beside it. A phone shows the canvas
// alone, the panes being pages there.
func (p *Project) renderCanvasPage() app.UI {
	column := app.Div().
		Attr("data-canvas-column", "1").
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("flex", "1").
		Style("min-width", "0").
		Style("min-height", "0").
		Body(p.renderPlacingNotice(), p.renderSceneCanvas())
	if p.compact {
		return app.Div().
			Attr("data-canvas-page", "1").
			Style("display", "flex").
			Style("flex-direction", "column").
			Style("flex", "1").
			Style("min-height", "0").
			Body(column)
	}
	body := []app.UI{column}
	if p.typesShown {
		body = append(body,
			p.renderPaneDivider(sceneWidgetTypes),
			p.renderScenePane(sceneWidgetTypes, p.renderWidgetTypesPage()))
	}
	if p.propertiesShown {
		body = append(body,
			p.renderPaneDivider(sceneProperties),
			p.renderScenePane(sceneProperties, p.renderPropertiesPage()))
	}
	return app.Div().
		Attr("data-canvas-page", "1").
		Style("display", "flex").
		Style("flex-direction", "row").
		Style("flex", "1").
		Style("min-height", "0").
		Body(body...)
}

// renderScenePane puts a page beside the canvas: the palette or the properties,
// its width the person's, its border dragged by the divider on its left.
func (p *Project) renderScenePane(page scenePage, content app.UI) app.UI {
	width := p.typesWidth
	name := "widget-types"
	if page == sceneProperties {
		width = p.propertiesWidth
		name = "properties"
	}
	return app.Div().
		Attr("data-scene-pane", name).
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("width", fmt.Sprintf("%dpx", width)).
		Style("flex-shrink", "0").
		Style("min-height", "0").
		Body(content)
}

// renderPaneDivider is the border a desktop drag resizes a pane by (task 101).
func (p *Project) renderPaneDivider(page scenePage) app.UI {
	side, name := "right", "properties"
	if page == sceneWidgetTypes {
		side, name = "types", "widget-types"
	}
	return app.Div().
		Attr("data-pane-divider", name).
		Attr("role", "separator").
		Attr("aria-orientation", "vertical").
		Attr("aria-label", "Resize the "+name+" pane").
		Style("width", "5px").
		Style("flex-shrink", "0").
		Style("cursor", "col-resize").
		Style("background", "var(--border)").
		Style("user-select", "none").
		// The two dividers run the same function: without a scope each, go-app
		// hands the first one the handler of the second (task 97, task 101).
		OnMouseDown(func(ctx app.Context, e app.Event) {
			e.PreventDefault()
			p.resizingPanelSide = side
			p.panelResizeStartX = e.Get("clientX").Float()
			if side == "types" {
				p.panelResizeStartWidth = p.typesWidth
			} else {
				p.panelResizeStartWidth = p.propertiesWidth
			}
		}, app.EventScope("pane-divider/"+side))
}

// renderPlacingNotice tells which WidgetType the next click places and how to
// drop it (task 101). The box keeps its place while nothing is armed, so the
// canvas above it never moves.
func (p *Project) renderPlacingNotice() app.UI {
	if p.placingTypeID == uuid.Nil {
		return app.Div().
			Attr("data-placing", "none").
			Style("display", "none")
	}
	name := "a widget"
	if wt, ok := p.widgetTypeByID(p.placingTypeID); ok {
		name = wt.Name
	}
	return app.Div().
		Attr("data-placing", p.placingTypeID.String()).
		Style("display", "flex").
		Style("align-items", "center").
		Style("gap", "10px").
		Style("flex-wrap", "wrap").
		Style("padding", "6px 12px").
		Style("border-bottom", "1px solid var(--accent)").
		Style("background", "var(--accent-bg)").
		Style("font-size", "13px").
		Body(
			app.Span().Text("Place "+name+": click the canvas. Esc cancels."),
			app.Div().Style("flex", "1"),
			uiutil.Button("Cancel", "", true, "Cancel placing the widget",
				uiutil.ButtonRow,
				func(ctx app.Context, _ app.Event) { p.cancelPlacing(ctx) }).
				Attr("data-placing-cancel", "1"),
		)
}

// ── Properties ──────────────────────────────────────────────────────────────

// renderPropertiesPage edits what is selected in the Scene (task 101): the
// Widget selected on the canvas — its geometry, name, ports and labels — or,
// with no Widget selected, the Scene's own fields: its size and its background
// HTML. A group says how many it holds and offers no editors. The name of the
// Scene is edited on the details, so it is not repeated here.
func (p *Project) renderPropertiesPage() app.UI {
	body := []app.UI{scenePageHead("Properties")}
	switch {
	case len(p.selectedWidgetIDs) > 1:
		body = append(body, p.renderMultiSelectionProperties())
	case len(p.selectedWidgetIDs) == 1:
		if found, ok := p.findWidget(p.selectedWidgetIDs[0]); ok {
			body = append(body, p.renderWidgetProperties(found))
		} else {
			body = append(body, app.Div().
				Style("font-size", "13px").
				Style("color", "var(--text-muted)").
				Text("Widget not found."))
		}
	default:
		body = append(body, p.renderSceneProperties())
	}
	return scenePageBodyPadded("data-scene-properties-page", "10px 12px", body...)
}
