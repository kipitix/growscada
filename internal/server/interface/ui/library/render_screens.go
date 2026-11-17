package library

import (
	"github.com/maxence-charriere/go-app/v11/pkg/app"
)

// ── The screens of a WidgetType (task 95 entry, task 97 body) ────────────────
//
// The details open the four screens of the type's definition: HTML Template,
// Script, Input Ports and Input Data. Each is a workspace beside the preview
// (task 96) and adds no step to the navigation chain; the panel's arrow goes
// back to the details. The editors themselves are the ones the single-screen
// editor had: task 97 rewrites them field by field.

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

// renderHTMLScreen is the HTML template of the type, with the live preview.
func (l *Library) renderHTMLScreen() app.UI {
	return l.renderTypeSplit(l.renderScreenBody(
		l.renderEditorColumn("HTML Template", "html-template", l.edit.html,
			l.editorInput(func(v string) { l.edit.html = v }), true),
	))
}

// renderScriptScreen is the script of the type, with the live preview.
func (l *Library) renderScriptScreen() app.UI {
	return l.renderTypeSplit(l.renderScreenBody(
		l.renderEditorColumn("Script", "script-editor", l.edit.script,
			l.editorInput(func(v string) { l.edit.script = v }), true),
	))
}

// renderInputPortsScreen is the input ports of the type: their names, types and
// descriptions, and the add form.
func (l *Library) renderInputPortsScreen() app.UI {
	return l.renderTypeSplit(l.renderScreenBody(l.renderInputPortsColumn()))
}

// renderInputDataScreen is the test values the preview feeds the ports.
func (l *Library) renderInputDataScreen() app.UI {
	return l.renderTypeSplit(l.renderScreenBody(l.renderInputDataColumn()))
}

// editorInput returns the OnInput of an editor setting its field by set. The
// preview follows the draft it types into, a moment after it stops.
func (l *Library) editorInput(set func(string)) func(app.Context, app.Event) {
	return func(ctx app.Context, e app.Event) {
		set(ctx.JSSrc().Get("value").String())
		ctx.Update()
	}
}
