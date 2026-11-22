package library

import (
	"strings"

	"github.com/google/uuid"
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

// renderTypeDetails draws the details of the open WidgetType: the name, the
// description, the language, the size, the entries into the screens and Delete
// below a line of its own (task 95, task 101).
func (l *Library) renderTypeDetails() app.UI {
	it, ok := l.findItem(l.selectedID)
	if !ok {
		return app.Div()
	}
	body := []app.UI{
		l.renderTypeName(),
		l.renderTypeDescription(it),
		l.renderTypeLanguage(it),
		l.renderTypeSize(it),
		l.renderTypeDanger(it),
	}
	return l.renderTypeSplit(l.renderScreenBody(
		app.Div().
			Attr("data-type-details", "1").
			Style("display", "flex").
			Style("flex-direction", "column").
			Style("flex", "1").
			Style("min-height", "0").
			Style("overflow-y", "auto").
			Body(body...),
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
			Title("Click to edit").
			Style("cursor", "text").
			OnClick(func(ctx app.Context, _ app.Event) {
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
			uiutil.IconButton(uiutil.IconCheck(), "ok", !l.savingField,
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

// renderTypeDanger is Delete, set apart from the fields by a line and below
// them all, as the picker's danger block is (task 82, task 95, task 101): a
// trash icon, and the confirmation that asks for the type's name under it.
func (l *Library) renderTypeDanger(it apiv0.WidgetTypeResponse) app.UI {
	body := []app.UI{
		app.Div().
			Attr("data-type-danger-line", "1").
			Text("Delete this Widget type"),
	}
	body = append(body, uiutil.DeleteIconButton("Delete the Widget type", !l.savingField,
		func(ctx app.Context, _ app.Event) { l.startDelete(ctx) }).
		Attr("data-type-delete", "1"))
	return app.Div().
		Attr("data-type-danger", "1").
		Body(body...)
}

// renderConfirm draws the modal confirmation of the library: the removal of the
// type or of a port, or the load of a saved state over unsaved changes (task
// 101). The type's name is read from the list on every render, so a rename
// elsewhere while the window is open updates the question and the name it asks
// to type (task 102).
func (l *Library) renderConfirm() app.UI {
	if l.confirm.Open && l.deletingTypeID != uuid.Nil {
		if it, ok := l.findItem(l.deletingTypeID); ok {
			if l.confirm.Name != it.Name {
				l.confirm.Error = ""
			}
			l.confirm.Title = `Delete the Widget type "` + it.Name + `"?`
			l.confirm.Name = it.Name
		}
	}
	return l.confirm.Render()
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
