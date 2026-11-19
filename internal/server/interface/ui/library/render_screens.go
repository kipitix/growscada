package library

import (
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// ── The screens of a WidgetType (task 95 entry, task 97 body) ────────────────
//
// The details open the four screens of the type's definition: HTML Template,
// Script, Input Ports and Input Data. Each is a workspace beside the preview
// (task 96) and adds no step to the navigation chain; the panel's arrow goes
// back to the details. The HTML template and the script are code editors, the
// ports are edited in place one field at a time, and the Input Data are the
// person's own test values, which never leave the browser.

// renderScreenBody wraps a screen's workspace under the screen's name, so the
// browser and the tests tell the screens apart.
func (l *Library) renderScreenBody(content app.UI) app.UI {
	return app.Div().
		Attr("data-type-screen", string(l.screen)).
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("flex", "1").
		Style("min-width", "0").
		Style("min-height", "0").
		Body(content)
}

// renderHTMLScreen is the HTML template of the type in a code editor, with the
// live preview.
func (l *Library) renderHTMLScreen() app.UI {
	return l.renderTypeSplit(l.renderScreenBody(
		l.renderCodeField("HTML Template", "html-template", screenHTML, l.edit.html,
			func(v string) { l.edit.html = v },
			func(ctx app.Context) { l.commitCodeField(ctx, screenHTML) },
			func(ctx app.Context) { l.revertCodeField(ctx, screenHTML) },
			l.screenFieldError(screenHTML)),
	))
}

// renderScriptScreen is the script of the type in a code editor, with the live
// preview.
func (l *Library) renderScriptScreen() app.UI {
	return l.renderTypeSplit(l.renderScreenBody(
		l.renderCodeField("Script", "script-editor", screenScript, l.edit.script,
			func(v string) { l.edit.script = v },
			func(ctx app.Context) { l.commitCodeField(ctx, screenScript) },
			func(ctx app.Context) { l.revertCodeField(ctx, screenScript) },
			l.screenFieldError(screenScript)),
	))
}

// renderInputPortsScreen is the input ports of the type: their names, types and
// descriptions edited in place, and the form that adds one.
func (l *Library) renderInputPortsScreen() app.UI {
	return l.renderTypeSplit(l.renderScreenBody(l.renderPortsWorkspace()))
}

// renderInputDataScreen is the test values the preview feeds the ports; they
// stay in this browser and reach no server (task 96).
func (l *Library) renderInputDataScreen() app.UI {
	return l.renderTypeSplit(l.renderScreenBody(l.renderInputDataWorkspace()))
}

// renderPortsWorkspace draws the ports of the type: one row per declared port,
// the row a new one is typed into while the "+" of the head is open, and the
// server's refusal under them. A declared row writes the whole list on the blur
// of its fields and ends in the red trash that asks for the port's name before
// it goes (task 96, task 97, task 101).
func (l *Library) renderPortsWorkspace() app.UI {
	rows := make([]app.UI, 0, len(l.edit.ports)+1)
	for i := range l.edit.ports {
		rows = append(rows, l.renderPortRow(i))
	}
	if l.addingPort {
		rows = append(rows, l.renderPortDraftRow())
	}
	emptyNote := app.If(len(l.edit.ports) == 0 && !l.addingPort, func() app.UI {
		return app.Div().
			Style("font-size", "12px").
			Style("color", "var(--text-muted)").
			Style("padding", "4px 0").
			Text("No ports defined.")
	})
	return app.Div().
		Attr("data-type-workspace", string(screenInputPorts)).
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("flex", "1").
		Style("min-width", "0").
		Style("min-height", "0").
		Body(
			app.Div().
				Attr("data-type-field-head", "1").
				Body(
					app.H3().Style("margin", "0").Text("Input Ports"),
					app.Div().Style("flex", "1"),
					uiutil.IconButton(uiutil.IconPlus(), "ok", !l.savingField && !l.addingPort,
						"Add an input port", uiutil.ButtonPage,
						func(ctx app.Context, _ app.Event) { l.startAddPort(ctx) }).
						Attr("data-type-port-add-open", "1"),
				),
			app.Div().
				Attr("data-type-ports", "1").
				Style("flex", "1").
				Style("min-height", "0").
				Style("overflow-y", "auto").
				Body(append([]app.UI{emptyNote}, rows...)...),
			l.renderTypeError(l.portsError),
		)
}

// renderPortDraftRow is the row a new port is typed into: its name, its type
// and its description, with the green tick that adds it and the cross that
// drops the row (task 101). It writes nothing until the tick or Enter asks for
// it.
func (l *Library) renderPortDraftRow() app.UI {
	return app.Div().
		Attr("data-type-port-draft", "1").
		Body(
			app.Div().
				Attr("data-type-port-row", "new").
				Body(
					app.Input().
						Attr("data-type-port-new", "name").
						Attr("id", "type-new-port-name").
						Attr("name", "new_port_name").
						Attr("aria-label", "New port name").
						Type("text").
						Placeholder("Port name (JS identifier)").
						Value(l.newPortName).
						AutoFocus(true).
						Disabled(l.savingField).
						OnInput(func(ctx app.Context, _ app.Event) {
							l.newPortName = ctx.JSSrc().Get("value").String()
						}).
						OnKeyDown(func(ctx app.Context, e app.Event) {
							switch e.Get("key").String() {
							case "Enter":
								l.addPort(ctx)
							case "Escape":
								l.cancelAddPort(ctx)
							}
						}),
					l.renderPortTypeSelectNew(),
					&selectSync{FieldID: "type-new-port-type", Value: l.newPortType},
					app.Input().
						Attr("data-type-port-new", "description").
						Attr("id", "type-new-port-description").
						Attr("aria-label", "New port description").
						Type("text").
						Placeholder("Description (optional)").
						Value(l.newPortDesc).
						Disabled(l.savingField).
						OnInput(func(ctx app.Context, _ app.Event) {
							l.newPortDesc = ctx.JSSrc().Get("value").String()
						}).
						OnKeyDown(func(ctx app.Context, e app.Event) {
							switch e.Get("key").String() {
							case "Enter":
								l.addPort(ctx)
							case "Escape":
								l.cancelAddPort(ctx)
							}
						}),
					// The buttons keep a field from blurring first: the blur's
					// write would take the add waiting behind it and drop it.
					app.Div().
						Style("display", "flex").
						Style("align-items", "center").
						Style("gap", "2px").
						OnMouseDown(func(ctx app.Context, e app.Event) { e.PreventDefault() }).
						Body(
							uiutil.IconButton(uiutil.IconCheck(), "ok", !l.savingField,
								"Add the input port", uiutil.ButtonRow,
								func(ctx app.Context, _ app.Event) { l.addPort(ctx) }).
								Attr("data-type-port-add-button", "1"),
							uiutil.IconButton(uiutil.IconClose(), "", !l.savingField,
								"Cancel the input port", uiutil.ButtonRow,
								func(ctx app.Context, _ app.Event) { l.cancelAddPort(ctx) }).
								Attr("data-type-port-add-cancel", "1"),
						),
					&valueSync{FieldID: "type-new-port-name", Value: l.newPortName},
					&valueSync{FieldID: "type-new-port-description", Value: l.newPortDesc},
				),
		)
}

// renderInputDataWorkspace draws one field per port: the value the preview
// feeds it, with the format of its type as the hint. A typed value updates the
// preview and LocalStorage at once and writes nothing anywhere else.
func (l *Library) renderInputDataWorkspace() app.UI {
	emptyNote := app.If(len(l.edit.ports) == 0, func() app.UI {
		return app.Div().
			Style("font-size", "12px").
			Style("color", "var(--text-muted)").
			Style("padding", "4px 0").
			Text("Define Input Ports first.")
	})
	rows := make([]app.UI, 0, len(l.edit.ports))
	for _, p := range l.edit.ports {
		portName := p.Name
		typeLabel := uiutil.TypeHintLabel(p.TypeHint)
		val := l.selectedInputValues()[portName]
		row := app.Tr().Body(
			app.Td().
				Style("padding", "4px 8px 4px 0").
				Style("font-size", "13px").
				Style("font-weight", "600").
				Style("white-space", "nowrap").
				Style("vertical-align", "middle").
				Text(portName),
			app.Td().
				Style("padding", "4px 6px").
				Style("vertical-align", "middle").
				Body(
					app.Span().
						Style("font-size", "11px").
						Style("padding", "2px 6px").
						Style("border-radius", "3px").
						Style("background", "var(--bg-hover)").
						Style("color", "var(--text-muted)").
						Style("white-space", "nowrap").
						Text(typeLabel),
				),
			app.Td().
				Style("padding", "4px 0").
				Style("width", "100%").
				Style("vertical-align", "middle").
				Body(
					&inputDataField{
						FieldID:     inputDataFieldID(l.selectedID, portName),
						Placeholder: inputDataPlaceholder(p.TypeHint),
						Val:         val,
						PortName:    portName,
						OnChange: func(ctx app.Context, v string) {
							l.setInputValue(ctx, portName, v)
						},
					},
				),
		)
		rows = append(rows, row)
	}
	tableUI := app.If(len(l.edit.ports) > 0, func() app.UI {
		return app.Table().
			Attr("data-type-input-data", "1").
			Style("width", "100%").
			Style("border-collapse", "collapse").
			Body(rows...)
	})
	return app.Div().
		Attr("data-type-workspace", string(screenInputData)).
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("flex", "1").
		Style("min-width", "0").
		Style("min-height", "0").
		Body(
			app.H3().Style("margin", "0 0 8px 0").Text("Input Data"),
			app.Div().
				Style("font-size", "12px").
				Style("color", "var(--text-muted)").
				Style("padding-bottom", "8px").
				Text("Test values of the preview: they stay in this browser and reach no server."),
			app.Div().
				Style("flex", "1").
				Style("min-height", "0").
				Style("overflow-y", "auto").
				Body(emptyNote, tableUI),
		)
}
