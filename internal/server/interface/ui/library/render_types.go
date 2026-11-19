package library

import (
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/draglist"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// libraryCSS is the layout of the editor of the Library mode: the list of
// WidgetTypes, the workspace of the type selected and its preview (task 93,
// task 101). It lives here, not in inline styles, because a media query cannot
// override an inline style: on a desktop the three columns stand side by side,
// on a phone one column at a time, and the list's rows are at least 44 px high.
// Every rule is scoped by data-widget-type or data-type-page, so the rest of the
// app is untouched.
const libraryCSS = `
[data-type-page] {
	display: flex;
	flex-direction: row;
	flex: 1;
	min-width: 0;
	min-height: 0;
	font-size: 13px;
}
/* A Draft with changes its saved states do not hold marks its button with a
   yellow dot, not with a line of text (task 101). */
[data-history-button][data-saved-state-unsaved="1"] {
	position: relative;
}
[data-history-button][data-saved-state-unsaved="1"]::after {
	content: "";
	position: absolute;
	top: -2px;
	right: -2px;
	width: 8px;
	height: 8px;
	border-radius: 50%;
	background: #e5a700;
	border: 1px solid var(--bg-elevated);
}
[data-widget-type] {
	display: flex;
	flex-direction: column;
	flex: 0 0 300px;
	min-height: 0;
	padding: 8px 12px;
	box-sizing: border-box;
	border-right: 1px solid var(--border);
	font-size: 13px;
}
[data-widget-type] [data-widget-type-header] {
	display: flex;
	align-items: center;
	gap: 8px;
	padding-bottom: 8px;
}
[data-widget-type] [data-widget-type-title] {
	margin: 0;
	font-size: 16px;
	white-space: nowrap;
	overflow: hidden;
	text-overflow: ellipsis;
}
[data-widget-type] [data-widget-type-create] {
	width: 36px;
	height: 36px;
	padding: 0;
	box-sizing: border-box;
}
[data-widget-type] [data-widget-type-rows] {
	flex: 1;
	min-height: 0;
	overflow-y: auto;
	outline: none;
}
[data-widget-type] [data-widget-type-rows]:focus-visible {
	box-shadow: inset 0 0 0 1px var(--accent);
	border-radius: 4px;
}
[data-widget-type] [data-widget-type-row] {
	display: flex;
	align-items: center;
	gap: 8px;
	box-sizing: border-box;
	min-height: 40px;
	padding: 4px;
	border-bottom: 1px solid var(--border);
	cursor: pointer;
	user-select: none;
}
[data-widget-type] [data-widget-type-row]:hover {
	background: var(--bg-hover);
}
[data-widget-type] [data-widget-type-row][data-selected="1"] {
	background: var(--accent);
	color: var(--accent-text);
}
[data-widget-type] [data-widget-type-name] {
	font-size: 14px;
	font-weight: 600;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
}
[data-widget-type] [data-widget-type-description] {
	font-size: 12px;
	color: var(--text-muted);
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
}
[data-widget-type] [data-widget-type-row][data-selected="1"] [data-widget-type-description] {
	color: var(--accent-text);
	opacity: 0.85;
}
[data-widget-type] [data-widget-type-description][data-empty="1"] {
	font-style: italic;
}
[data-widget-type] [data-widget-type-grip],
[data-widget-type] [data-widget-type-grip-space] {
	width: 20px;
	height: 24px;
	flex-shrink: 0;
}
[data-widget-type] [data-widget-type-grip] {
	display: inline-flex;
	align-items: center;
	justify-content: center;
	cursor: grab;
	color: var(--text-muted);
}
[data-widget-type] [data-widget-type-grip]:active {
	cursor: grabbing;
}
[data-library-type-name] {
	display: flex;
	flex-direction: column;
	align-items: flex-start;
	gap: 4px;
}
[data-library-type-name] [data-type-name-input] {
	width: 100%;
	max-width: 480px;
	box-sizing: border-box;
	padding: 4px 6px;
	border: 1px solid var(--border-input);
	border-radius: 4px;
	background: var(--input-bg);
	color: var(--text);
	font-family: inherit;
	font-size: 20px;
}
/* The pencil of the name and the tick and the cross of its edit are quieter
   than the list's actions — no frame of their own and a smaller square — so
   they read as a hint beside the text (task 82, task 93). */
[data-library-type-name] [data-type-quiet],
[data-library-type-description-row] [data-type-desc-quiet] {
	width: 28px;
	height: 28px;
	padding: 0;
	box-sizing: border-box;
	opacity: 0.55;
}
[data-library-type-name] [data-type-quiet]:hover,
[data-library-type-name] [data-type-quiet]:focus-visible,
[data-library-type-description-row] [data-type-desc-quiet]:hover,
[data-library-type-description-row] [data-type-desc-quiet]:focus-visible {
	opacity: 1;
}
[data-library-type-name] [data-type-edit-actions],
[data-library-type-description-row] [data-type-edit-actions] {
	display: flex;
	align-items: center;
	gap: 4px;
}
[data-library-type-name] [data-type-edit-action],
[data-library-type-description-row] [data-type-edit-action] {
	width: 28px;
	height: 28px;
	padding: 0;
	box-sizing: border-box;
}
/* The workspace of the type selected and the screens above its details
   (task 95, task 101): the middle column of the editor, the preview panel
   beside it, a phone's strip above it instead. */
[data-type-split] {
	display: flex;
	flex-direction: row;
	flex: 1;
	min-width: 0;
	min-height: 0;
	overflow: hidden;
	gap: 8px;
	padding: 8px 16px;
	box-sizing: border-box;
}
[data-type-empty] {
	display: flex;
	align-items: center;
	justify-content: center;
	flex: 1;
	min-width: 0;
	padding: 16px;
	text-align: center;
	color: var(--text-muted);
	font-size: 13px;
}
[data-type-preview-divider] {
	width: 5px;
	flex-shrink: 0;
	cursor: col-resize;
	background: var(--border);
	user-select: none;
}
[data-type-preview] {
	display: flex;
	flex-direction: column;
	flex-shrink: 0;
	min-height: 0;
}
[data-type-preview-header] {
	display: flex;
	align-items: center;
	gap: 8px;
	padding-bottom: 8px;
}
[data-type-preview-toggle] {
	width: 28px;
	height: 28px;
	padding: 0;
	box-sizing: border-box;
	opacity: 0.6;
}
[data-type-preview-body] {
	flex: 1;
	min-height: 0;
	overflow: auto;
	border: 1px solid var(--border);
	border-radius: 4px;
}
[data-type-preview-body][data-collapsed="1"] {
	display: none;
}
/* The workspace of a screen (task 97): the field's name with its tick and
   cross, the editor under them, and the ports edited one row at a time. */
[data-type-field-head] {
	display: flex;
	align-items: center;
	gap: 8px;
	padding-bottom: 8px;
}
[data-type-field-head] h3 {
	margin: 0;
	font-size: 13px;
}
[data-type-port-row] {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 6px;
	padding: 4px 0;
	border-bottom: 1px solid var(--border);
}
[data-type-port-row] input[data-type-port-field] {
	box-sizing: border-box;
	padding: 3px 6px;
	font-size: 12px;
	border: 1px solid var(--border-input);
	border-radius: 3px;
	background: var(--input-bg);
	color: var(--text);
}
[data-type-port-row] input[data-type-port-field="name"] {
	width: 150px;
	flex-shrink: 0;
}
[data-type-port-row] input[data-type-port-field="description"] {
	flex: 1;
	min-width: 0;
}
[data-type-port-row] select[data-type-port-field="type"] {
	flex-shrink: 0;
}
[data-type-port-row] input[data-type-port-new],
[data-type-port-row] select[data-type-port-new] {
	box-sizing: border-box;
	padding: 3px 6px;
	font-size: 12px;
	border: 1px solid var(--border-input);
	border-radius: 3px;
	background: var(--input-bg);
	color: var(--text);
}
[data-type-port-row] input[data-type-port-new="name"] {
	width: 150px;
	flex-shrink: 0;
}
[data-type-port-row] input[data-type-port-new="description"] {
	flex: 1;
	min-width: 120px;
}
[data-type-port-row] select[data-type-port-new="type"] {
	flex-shrink: 0;
}
[data-type-port-row] [data-type-port-remove] {
	flex-shrink: 0;
}
[data-library-type-description-row] {
	display: flex;
	flex-direction: column;
	align-items: flex-start;
	gap: 4px;
	margin-top: 12px;
}
[data-type-description-input] {
	width: 100%;
	max-width: 480px;
	box-sizing: border-box;
	padding: 4px 6px;
	border: 1px solid var(--border-input);
	border-radius: 4px;
	background: var(--input-bg);
	color: var(--text);
	font-family: inherit;
	font-size: 13px;
}
[data-type-description][data-empty="1"] {
	color: var(--text-muted);
	font-style: italic;
}
[data-type-field-label] {
	font-size: 12px;
	color: var(--text-muted);
	min-width: 110px;
}
[data-type-language-row],
[data-type-size-row] {
	display: flex;
	align-items: center;
	gap: 8px;
	flex-wrap: wrap;
	margin-top: 12px;
}
[data-type-size-row] input {
	width: 72px;
	box-sizing: border-box;
	padding: 4px 6px;
	border: 1px solid var(--border-input);
	border-radius: 4px;
	background: var(--input-bg);
	color: var(--text);
	font-size: 13px;
}
[data-type-danger] {
	margin-top: auto;
	padding-top: 16px;
}
[data-type-danger-line] {
	padding: 12px 0 6px 0;
	border-top: 1px solid var(--border);
	font-size: 12px;
	color: var(--text-muted);
}
[data-type-delete-confirm-panel] {
	display: flex;
	flex-direction: column;
	gap: 6px;
	max-width: 420px;
}
[data-type-delete-confirm-panel] input {
	box-sizing: border-box;
	padding: 6px 8px;
	border: 1px solid var(--border-input);
	border-radius: 4px;
	background: var(--input-bg);
	color: var(--text);
	font-size: 13px;
}
@media (max-width: 720px) {
	/* One column at a time (task 101): the list, or the workspace of the type
	   it opened. The empty note is a desktop's: a phone shows the list. */
	[data-type-page] {
		flex-direction: column;
	}
	[data-type-page][data-type-open="1"] [data-widget-type] {
		display: none;
	}
	[data-type-page][data-type-open="0"] [data-type-split] {
		display: none;
	}
	[data-type-empty] {
		display: none;
	}
	[data-widget-type] {
		flex: 1;
		border-right: none;
		padding: 4px 8px;
	}
	[data-widget-type] [data-widget-type-create] {
		width: 44px;
		height: 44px;
	}
	[data-widget-type] [data-widget-type-row] {
		min-height: 56px;
		padding: 6px;
	}
	[data-widget-type] [data-widget-type-grip],
	[data-widget-type] [data-widget-type-grip-space] {
		width: 32px;
		height: 44px;
	}
	[data-widget-type] [data-widget-type-grip] {
		touch-action: none;
	}
	[data-library-type-name] [data-type-quiet],
	[data-library-type-name] [data-type-edit-action],
	[data-library-type-description-row] [data-type-desc-quiet],
	[data-library-type-description-row] [data-type-edit-action] {
		width: 44px;
		height: 44px;
	}
	/* A phone scrolls the workspace as one column (task 101): the preview strip
	   goes by with the page, so the fields and the danger block at the bottom
	   are all reachable, instead of a tiny pane scrolling inside a fixed row. */
	[data-type-split] {
		flex-direction: column;
		padding: 4px 8px;
		overflow-y: auto !important;
	}
	[data-type-screen] {
		flex: none !important;
		min-height: auto !important;
	}
	[data-type-details] {
		flex: none !important;
		overflow-y: visible !important;
	}
	[data-type-workspace] {
		flex: none !important;
	}
	[data-type-code] {
		height: 45vh;
		flex: none !important;
	}
	[data-type-preview-divider] {
		display: none;
	}
	[data-type-preview] {
		order: -1;
		width: auto !important;
		height: 30vh;
		padding-bottom: 6px;
		border-bottom: 1px solid var(--border);
	}
	[data-type-preview][data-collapsed="1"] {
		height: auto;
	}
	[data-type-preview-toggle] {
		width: 44px;
		height: 44px;
	}
	[data-type-field-head] [data-type-edit-action] {
		width: 44px;
		height: 44px;
	}
	[data-type-port-row] {
		flex-wrap: wrap;
	}
	/* The description takes a line of its own when the name and the type
	   leave no room for it: shrinking to a sliver is no field to type in. */
	[data-type-port-row] input[data-type-port-field="description"],
	[data-type-port-row] input[data-type-port-new="description"] {
		min-width: 120px;
	}
	[data-type-port-row] input[data-type-port-field="name"],
	[data-type-port-row] input[data-type-port-field="description"],
	[data-type-port-row] input[data-type-port-new],
	[data-type-port-row] select,
	[data-type-port-row] [data-type-port-remove] {
		min-height: 44px;
	}
	[data-type-preview-body] {
		width: 100%;
	}
	[data-type-name-input],
	[data-type-description-input],
	[data-type-size-row] input,
	[data-type-delete],
	[data-type-delete-cancel],
	[data-type-delete-confirm-panel] button {
		min-height: 44px;
	}
	[data-type-delete-confirm-panel] input {
		min-height: 44px;
	}
}
/* A phone's folded strip is a phone's own: a desktop screen always shows the
   preview panel, and the chevron belongs to the phone (task 96). */
@media (min-width: 721px) {
	[data-type-preview-body][data-collapsed="1"] {
		display: block;
	}
	[data-type-preview-toggle] {
		display: none;
	}
}
`

// typeListID is what the drag finds the list by: the page's one list, whatever
// library it shows, so the pointer gesture installed once at mount keeps
// working when the person opens another library or returns from a type.
const typeListID = "list"

// renderEditorPage is the editor of the library: the list of its WidgetTypes,
// the workspace of the type selected and the preview of that type (task 93,
// task 101). A desktop screen shows the three side by side, a phone one column
// at a time.
func (l *Library) renderEditorPage() app.UI {
	open := l.typeShown()
	return app.Div().
		Attr("data-type-page", "1").
		Attr("data-type-open", uiutil.FlagAttr(open)).
		Body(
			app.Style().Text(draglist.CSS("widget-type")+libraryCSS),
			l.renderTypesColumn(),
			l.renderTypeWorkspace(open),
		)
}

// renderTypesColumn is the list of the selected library's WidgetTypes, the left
// column of the editor: its header and its scrolling rows.
func (l *Library) renderTypesColumn() app.UI {
	return app.Div().
		Attr("data-widget-type", typeListID).
		Attr("data-widget-type-library", l.libraryID.String()).
		Attr("data-dragging", uiutil.FlagAttr(l.draggingType)).
		Body(
			l.renderTypesHeader(),
			app.Div().
				Attr("data-widget-type-rows", "true").
				Attr("id", l.rowsID()).
				Attr("role", "listbox").
				Attr("aria-label", "Widget types").
				TabIndex(0).
				OnKeyDown(l.onTypesKey).
				Body(l.renderTypeRows()...),
		)
}

// renderTypeWorkspace is the middle column: the details of the type selected
// with the screens above them, or the quiet note of a desktop screen without a
// type. A phone shows the list alone until a type is opened (task 101).
func (l *Library) renderTypeWorkspace(open bool) app.UI {
	if open {
		return l.renderTypePage()
	}
	return app.Div().
		Attr("data-type-empty", "1").
		Text("Select a Widget type to see its details.")
}

// renderTypesHeader is the list's header: what it lists and Create.
func (l *Library) renderTypesHeader() app.UI {
	return app.Div().
		Attr("data-widget-type-header", "true").
		Body(
			app.H2().
				Attr("data-widget-type-title", "true").
				Text(contentName),
			app.Div().Style("flex", "1"),
			uiutil.IconButton(uiutil.IconPlus(), "ok", l.libraryID != uuid.Nil,
				"Create a Widget type", uiutil.ButtonPage,
				func(ctx app.Context, _ app.Event) { l.createItem(ctx) }).
				Attr("data-widget-type-create", "1"),
		)
}

// renderTypeRows draws the rows in the order the page shows them, or the
// placeholder of an empty list.
func (l *Library) renderTypeRows() []app.UI {
	if l.libraryID == uuid.Nil {
		return []app.UI{l.quietLine("Create a library first.")}
	}
	shown := l.shownTypes()
	if l.reloader.Loading() && len(shown) == 0 {
		return []app.UI{l.quietLine("Loading…")}
	}
	if len(shown) == 0 {
		return []app.UI{l.quietLine("No widget types found.")}
	}
	rows := make([]app.UI, len(shown))
	for i, it := range shown {
		rows[i] = l.renderTypeRow(i, it)
	}
	return rows
}

// quietLine is the muted text of an empty or loading list.
func (l *Library) quietLine(text string) app.UI {
	return app.Div().
		Style("padding", "8px 0").
		Style("font-size", "13px").
		Style("color", "var(--text-muted)").
		Text(text)
}

// renderTypeRow is one WidgetType: the handle where the order can be arranged,
// its name and its description (task 93, task 94).
func (l *Library) renderTypeRow(index int, it apiv0.WidgetTypeResponse) app.UI {
	id := it.ID
	body := []app.UI{}
	if l.sortableTypes() {
		body = append(body, l.renderTypeGrip(index, it))
	} else {
		body = append(body, app.Span().Attr("data-widget-type-grip-space", "1"))
	}
	description := it.Description
	if strings.TrimSpace(description) == "" {
		description = emptyDescription
	}
	body = append(body, app.Div().
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("flex", "1").
		Style("min-width", "0").
		Body(
			app.Div().
				Attr("data-widget-type-name", "true").
				Text(it.Name),
			app.Div().
				Attr("data-widget-type-description", "true").
				Attr("data-empty", uiutil.FlagAttr(strings.TrimSpace(it.Description) == "")).
				Text(description),
		))
	selected := id == l.selectedID
	return app.Div().
		Attr("data-widget-type-row", id.String()).
		Attr("data-widget-type-index", strconv.Itoa(index)).
		Attr("id", l.rowID(id)).
		Attr("role", "option").
		Attr("aria-selected", uiutil.BoolAttr(selected)).
		Attr("data-selected", uiutil.FlagAttr(selected)).
		Body(body...).
		OnClick(func(ctx app.Context, _ app.Event) {
			l.clickType(ctx, id)
		}, app.EventScope("open-type/"+id.String())).
		OnDragOver(func(ctx app.Context, e app.Event) {
			e.PreventDefault()
		}).
		OnDrop(func(ctx app.Context, e app.Event) {
			e.PreventDefault()
			from := l.dragFromType
			l.dragFromType, l.draggingType = -1, false
			if from >= 0 {
				l.moveType(ctx, from, index)
			}
			ctx.Update()
			// The position is part of the identity: go-app reuses an element
			// whose handler it thinks is the same one.
		}, app.EventScope("drop-type/"+id.String()+"/"+strconv.Itoa(index)))
}

// renderTypeGrip is the handle a drag of the row starts on: the browser's own
// on a desktop screen, a pointer on a phone (task 93). Its click is not a click
// on the row, so a drag never opens the type.
func (l *Library) renderTypeGrip(index int, it apiv0.WidgetTypeResponse) app.UI {
	id := it.ID
	return app.Span().
		Attr("data-widget-type-grip", "1").
		Attr("title", "Drag to reorder").
		Draggable(true).
		OnClick(func(ctx app.Context, e app.Event) {
			e.StopImmediatePropagation()
		}, app.EventScope("grip-click/"+id.String()+"/"+strconv.Itoa(index))).
		OnDragStart(func(ctx app.Context, e app.Event) {
			l.dragFromType, l.draggingType = index, true
			data := e.Get("dataTransfer")
			data.Set("effectAllowed", "move")
			data.Call("setData", "text/plain", id.String())
			ctx.Update()
		}, app.EventScope("type-drag-start/"+id.String()+"/"+strconv.Itoa(index))).
		OnDragEnd(func(ctx app.Context, _ app.Event) {
			l.dragFromType, l.draggingType = -1, false
			ctx.Update()
		}, app.EventScope("type-drag-end/"+id.String()+"/"+strconv.Itoa(index))).
		Body(uiutil.IconGrip())
}

// renderTypeName is the name of the type shown, edited in place: a double
// click on a desktop screen or the pencil on a phone, with the field's tick and
// cross (task 93, task 95). A created type opens with the field already in
// editing, and the server's refusal is shown under it with the name kept.
func (l *Library) renderTypeName() app.UI {
	it, ok := l.findItem(l.selectedID)
	if !ok {
		return app.Div()
	}
	var name app.UI
	if l.editingID == it.ID {
		name = app.Input().
			Attr("data-type-name-input", "true").
			Attr("id", "widget-type-name").
			Attr("name", "name").
			Type("text").
			Value(l.editingName).
			Placeholder("Name").
			AutoFocus(true).
			OnInput(func(ctx app.Context, _ app.Event) {
				l.editingName = ctx.JSSrc().Get("value").String()
			}).
			OnBlur(func(ctx app.Context, _ app.Event) {
				l.commitEdit(ctx)
			}).
			OnKeyDown(func(ctx app.Context, e app.Event) {
				switch e.Get("key").String() {
				case "Enter":
					l.commitEdit(ctx)
				case "Escape":
					l.cancelEditing(ctx)
				}
			})
	} else {
		name = app.H2().
			Attr("data-type-name", "1").
			Style("margin", "0").
			Style("font-size", "20px").
			Style("word-break", "break-word").
			Text(it.Name).
			Title("Double-click to edit").
			OnDblClick(func(ctx app.Context, _ app.Event) {
				l.startEditing(it.ID, it.Name)
				ctx.Update()
			}, app.EventScope("edit-type-name/"+it.ID.String()))
	}
	var trailing app.UI
	if l.editingID == it.ID {
		trailing = l.renderFieldActions("type-name", "Save the name", l.commitEdit, l.cancelEditing)
	} else {
		trailing = uiutil.IconButton(uiutil.IconPencil(), "ghost", !l.savingField,
			"Change the name", uiutil.ButtonPage,
			func(ctx app.Context, _ app.Event) {
				l.startEditing(it.ID, it.Name)
				ctx.Update()
			}).
			Attr("data-type-quiet", "1")
	}
	return app.Div().
		Attr("data-library-type-name", "true").
		Body(
			app.Div().
				Style("display", "flex").
				Style("align-items", "flex-start").
				Style("gap", "8px").
				Body(name, trailing),
			l.renderTypeError(l.nameError),
		)
}
