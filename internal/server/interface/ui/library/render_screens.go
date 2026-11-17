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
		l.renderCodeField("HTML Template", "html-template", string(screenHTML), l.edit.html,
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
		l.renderCodeField("Script", "script-editor", string(screenScript), l.edit.script,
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

// renderPortsWorkspace draws the ports of the type and the add form: the tick
// and the cross in the head apply or drop the edits of the list, a port is
// added and removed with a button of its own, and the server's refusal sits
// under the form (task 96, task 97).
func (l *Library) renderPortsWorkspace() app.UI {
	rows := make([]app.UI, 0, len(l.edit.ports))
	for i := range l.edit.ports {
		rows = append(rows, l.renderPortRow(i))
	}
	emptyNote := app.If(len(l.edit.ports) == 0, func() app.UI {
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
					l.renderFieldActions("Apply the input ports", l.commitPorts, l.revertPorts),
				),
			app.Div().
				Attr("data-type-ports", "1").
				Style("flex", "1").
				Style("min-height", "0").
				Style("overflow-y", "auto").
				Body(append([]app.UI{emptyNote}, rows...)...),
			l.renderAddPortForm(),
			l.renderTypeError(l.portsError),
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
