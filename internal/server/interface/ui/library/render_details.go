package library

import (
	"strconv"
	"strings"

	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// ── The details of a WidgetType (task 95) ────────────────────────────────────
//
// The details are the hub of the type: its name and description edited in
// place, the script language read-only, the default size and the preview
// beside them, the four buttons that open the screens of the definition, and
// Delete below a line of its own. Every field applies on its own blur; there
// is no Apply button (task 96).

// renderTypeDetails draws the details of the open WidgetType.
func (l *Library) renderTypeDetails() app.UI {
	it, ok := l.findItem(l.selectedID)
	if !ok {
		return app.Div()
	}
	return l.renderTypeSplit(l.renderScreenBody(
		app.Div().
			Attr("data-type-details", "1").
			Style("display", "flex").
			Style("flex-direction", "column").
			Style("flex", "1").
			Style("min-height", "0").
			Style("overflow-y", "auto").
			Body(
				l.renderTypeName(),
				l.renderTypeDescription(it),
				l.renderTypeLanguage(it),
				l.renderTypeSize(it),
				l.renderTypeEntries(),
				l.renderTypeDanger(it),
			),
	))
}

// renderTypeDescription is the description of the type, edited in place with
// the same tick and cross as the name: Enter breaks the line and a blur saves
// it (task 94, task 95).
func (l *Library) renderTypeDescription(it apiv0.WidgetTypeResponse) app.UI {
	var body app.UI
	if l.descEditing {
		body = app.Textarea().
			Attr("data-type-description-input", "true").
			Attr("id", "widget-type-description").
			Attr("name", "description").
			Rows(3).
			Attr("placeholder", emptyDescription).
			Text(l.descValue).
			AutoFocus(true).
			OnInput(func(ctx app.Context, _ app.Event) {
				l.descValue = ctx.JSSrc().Get("value").String()
			}).
			OnBlur(func(ctx app.Context, _ app.Event) {
				l.commitDescription(ctx)
			}).
			OnKeyDown(func(ctx app.Context, e app.Event) {
				switch {
				case e.Get("key").String() == "Escape":
					e.PreventDefault()
					l.cancelDescriptionEdit(ctx)
				case e.Get("key").String() == "Enter" && (e.Get("ctrlKey").Bool() || e.Get("metaKey").Bool()):
					e.PreventDefault()
					l.commitDescription(ctx)
				}
			})
	} else {
		text := it.Description
		empty := strings.TrimSpace(text) == ""
		if empty {
			text = emptyDescription
		}
		body = app.Div().
			Attr("data-type-description", "1").
			Attr("data-empty", uiutil.FlagAttr(empty)).
			Style("white-space", "pre-wrap").
			Style("word-break", "break-word").
			Text(text).
			Title("Double-click to edit").
			OnDblClick(func(ctx app.Context, _ app.Event) {
				l.startDescriptionEdit(ctx)
			}, app.EventScope("edit-description/"+it.ID.String()))
	}
	trailing := l.renderDescriptionAction()
	return app.Div().
		Attr("data-library-type-description-row", "true").
		Body(
			app.Div().
				Style("display", "flex").
				Style("align-items", "flex-start").
				Style("gap", "8px").
				Body(
					app.Div().Body(body),
					trailing,
				),
			l.renderTypeError(l.descError),
		)
}

// renderDescriptionAction is the pencil of the description or, while it is
// edited, the pair its edit carries.
func (l *Library) renderDescriptionAction() app.UI {
	if l.descEditing {
		return l.renderFieldActions("type-description", "Save the description", l.commitDescription, l.cancelDescriptionEdit)
	}
	return uiutil.IconButton(uiutil.IconPencil(), "ghost", !l.savingField,
		"Change the description", uiutil.ButtonPage,
		func(ctx app.Context, _ app.Event) { l.startDescriptionEdit(ctx) }).
		Attr("data-type-desc-quiet", "1")
}

// renderFieldActions is the pair an open field carries in place of its pencil:
// a tick that saves the change and a cross that drops it (task 82, task 95).
// The wrapper keeps the field from blurring, so neither tap commits behind the
// button's own back. scope tells the pair of one field from the pair of another
// element the same position may show: go-app compares handlers by the code of
// their function alone, so two fields' ticks are one handler to it without it
// (task 97).
func (l *Library) renderFieldActions(scope, saveTitle string, onOK, onCancel func(app.Context)) app.UI {
	return app.Div().
		Attr("data-type-edit-actions", "1").
		OnMouseDown(func(ctx app.Context, e app.Event) {
			e.PreventDefault()
		}).
		Body(
			uiutil.IconButton(uiutil.IconCheck(), "", !l.savingField,
				saveTitle, uiutil.ButtonPage,
				func(ctx app.Context, _ app.Event) { onOK(ctx) }, app.EventScope(scope)).
				Attr("data-type-edit-ok", "1").
				Attr("data-type-edit-action", "1"),
			uiutil.IconButton(uiutil.IconClose(), "", true,
				"Discard the change", uiutil.ButtonPage,
				func(ctx app.Context, _ app.Event) { onCancel(ctx) }, app.EventScope(scope)).
				Attr("data-type-edit-cancel", "1").
				Attr("data-type-edit-action", "1"),
		)
}

// renderTypeLanguage is the script language of the type, read-only for now:
// one engine runs the scripts, and the field becomes a select when there are
// more (task 96).
func (l *Library) renderTypeLanguage(it apiv0.WidgetTypeResponse) app.UI {
	return app.Div().
		Attr("data-type-language-row", "1").
		Body(
			app.Span().Attr("data-type-field-label", "1").Text("Script language"),
			app.Span().
				Attr("data-type-language", "1").
				Title("The script language is read-only: one engine runs the scripts").
				Text(it.ScriptLanguage),
		)
}

// renderTypeSize is the default size of a Widget placed from this type: two
// numbers, applied together when either field loses the focus (task 95).
func (l *Library) renderTypeSize(it apiv0.WidgetTypeResponse) app.UI {
	return app.Div().
		Attr("data-type-size-row", "1").
		Body(
			app.Span().Attr("data-type-field-label", "1").Text("Default size"),
			app.Input().
				Attr("data-type-size", "width").
				Attr("id", "type-size-width").
				Attr("name", "default_width").
				Attr("aria-label", "Default width").
				Type("number").
				Attr("min", "1").
				Value(l.sizeWidth).
				Disabled(l.savingField).
				Style("width", "72px").
				OnInput(func(ctx app.Context, _ app.Event) {
					l.sizeWidth = ctx.JSSrc().Get("value").String()
				}).
				OnBlur(func(ctx app.Context, _ app.Event) {
					l.commitSize(ctx)
				}).
				OnKeyDown(func(ctx app.Context, e app.Event) {
					switch e.Get("key").String() {
					case "Enter":
						l.commitSize(ctx)
					case "Escape":
						l.revertSize(ctx)
					}
				}),
			app.Span().Text("×"),
			app.Input().
				Attr("data-type-size", "height").
				Attr("id", "type-size-height").
				Attr("name", "default_height").
				Attr("aria-label", "Default height").
				Type("number").
				Attr("min", "1").
				Value(l.sizeHeight).
				Disabled(l.savingField).
				Style("width", "72px").
				OnInput(func(ctx app.Context, _ app.Event) {
					l.sizeHeight = ctx.JSSrc().Get("value").String()
				}).
				OnBlur(func(ctx app.Context, _ app.Event) {
					l.commitSize(ctx)
				}).
				OnKeyDown(func(ctx app.Context, e app.Event) {
					switch e.Get("key").String() {
					case "Enter":
						l.commitSize(ctx)
					case "Escape":
						l.revertSize(ctx)
					}
				}),
			&valueSync{FieldID: "type-size-width", Value: l.sizeWidth},
			&valueSync{FieldID: "type-size-height", Value: l.sizeHeight},
			l.renderTypeError(l.sizeError),
		)
}

// renderTypeEntries is the four ways into the screens of the definition, each
// saying what it holds in brief: the lines of the template and the script, the
// ports, the values of Input Data (task 95).
func (l *Library) renderTypeEntries() app.UI {
	entries := []struct {
		screen typeScreen
		label  string
		brief  string
	}{
		{screenHTML, "HTML Template", linesLabel(l.edit.html)},
		{screenScript, "Script", linesLabel(l.edit.script)},
		{screenInputPorts, "Input Ports", strconv.Itoa(len(l.edit.ports))},
		{screenInputData, "Input Data", valuesLabel(l.selectedInputValues())},
	}
	rows := make([]app.UI, 0, len(entries))
	for _, entry := range entries {
		e := entry
		rows = append(rows, uiutil.Button(e.label+" · "+e.brief, "", !l.savingField,
			"Open "+e.label, uiutil.ButtonPage,
			func(ctx app.Context, _ app.Event) { l.enterScreen(ctx, e.screen) }).
			Attr("data-type-entry", string(e.screen)))
	}
	return app.Div().
		Attr("data-type-entries", "1").
		Body(rows...)
}

// renderTypeDanger is Delete, set apart by a line of its own and below them
// all: removing the type is not one more button of the definition (task 82,
// task 95).
func (l *Library) renderTypeDanger(it apiv0.WidgetTypeResponse) app.UI {
	body := []app.UI{
		app.Div().
			Attr("data-type-danger-line", "1").
			Text("Delete this Widget type"),
	}
	if l.deleting {
		body = append(body, l.renderDeleteConfirm(it))
	} else {
		body = append(body, uiutil.Button("Delete", "error",
			!l.savingField, "Delete the Widget type", uiutil.ButtonPage,
			func(ctx app.Context, _ app.Event) { l.startDelete(ctx) }).
			Attr("data-type-delete", "1"))
	}
	return app.Div().
		Attr("data-type-danger", "1").
		Body(body...)
}

// renderDeleteConfirm asks for the name of the type being deleted: the button
// that follows removes it for good, so it is typed, never clicked by accident
// (task 82, task 95).
func (l *Library) renderDeleteConfirm(it apiv0.WidgetTypeResponse) app.UI {
	return app.Div().
		Attr("data-type-delete-confirm-panel", "1").
		Body(
			app.Div().
				Attr("data-type-delete-question", "1").
				Text(`Delete the Widget type "`+it.Name+`"?`),
			app.Div().
				Attr("data-type-delete-hint", "1").
				Text(`Type "`+it.Name+`" to confirm:`),
			app.Input().
				Attr("data-type-delete-input", "1").
				Attr("id", "widget-type-delete-name").
				Attr("name", "delete-name").
				Type("text").
				Value(l.deleteValue).
				Placeholder(it.Name).
				AutoFocus(true).
				OnInput(func(ctx app.Context, _ app.Event) {
					l.deleteValue = ctx.JSSrc().Get("value").String()
				}).
				OnKeyDown(func(ctx app.Context, e app.Event) {
					switch e.Get("key").String() {
					case "Enter":
						l.commitDelete(ctx)
					case "Escape":
						l.cancelDelete(ctx)
					}
				}),
			l.renderTypeError(l.deleteError),
			app.Div().
				Style("display", "flex").
				Style("gap", "6px").
				Style("margin-top", "8px").
				Body(
					uiutil.Button("Delete", "error", !l.savingField,
						"Delete the Widget type for good", uiutil.ButtonPage,
						func(ctx app.Context, _ app.Event) { l.commitDelete(ctx) }).
						Attr("data-type-delete-confirm", "1"),
					uiutil.Button("Cancel", "", true,
						"Keep the Widget type", uiutil.ButtonPage,
						func(ctx app.Context, _ app.Event) { l.cancelDelete(ctx) }),
				),
		)
}

// renderTypeError is the server's refusal of a field, shown under it with the
// text typed kept (task 95).
func (l *Library) renderTypeError(text string) app.UI {
	if text == "" {
		return app.Div().Style("display", "none")
	}
	return app.Div().
		Attr("role", "alert").
		Attr("data-type-error", "1").
		Style("padding", "4px 8px").
		Style("font-size", "12px").
		Style("border", "1px solid var(--error-border)").
		Style("border-radius", "4px").
		Style("background", "var(--error-bg)").
		Style("color", "var(--error)").
		Text(text)
}

// linesLabel says how many lines a template or a script holds, in the brief of
// its entry button.
func linesLabel(text string) string {
	if strings.TrimSpace(text) == "" {
		return "empty"
	}
	lines := strings.Count(strings.TrimRight(text, "\n"), "\n") + 1
	if lines == 1 {
		return "1 line"
	}
	return strconv.Itoa(lines) + " lines"
}

// valuesLabel says how many Input Data values the ports hold, in the brief of
// its entry button: the ones the person entered, not the ports.
func valuesLabel(values map[string]string) string {
	filled := 0
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			filled++
		}
	}
	if filled == 1 {
		return "1 value"
	}
	return strconv.Itoa(filled) + " values"
}
