package project

import (
	"strconv"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

var tagTypes = []string{"string", "boolean", "integer"}

// The panes of the Tags page: the list of the tags, or the properties of the
// tag chosen. On a desktop screen both are shown and the pane only says which
// one a phone would show.
const (
	tagsList    = "list"
	tagsDetails = "details"
)

// renderTagsPage is the Tags page of the Project mode (task 98, task 102): the
// list of the tags — the handle of the person's order, the name, the type, the
// supplier and the description —, and the form of the selected tag's
// definition, or the form of a new one.
func (p *Project) renderTagsPage() app.UI {
	return app.Div().
		Attr("data-tags-page", "true").
		Attr("data-screen", p.tagsScreenName()).
		Body(
			app.Style().Text(tagsPageCSS+tagDragCSS),
			p.renderTagListColumn(),
			p.renderTagDetails(),
		)
}

// tagsScreenName is the pane a phone shows: the properties whenever there is
// something to show there (task 98).
func (p *Project) tagsScreenName() string {
	if p.tagsScreen == tagsDetails && (p.creatingTag || p.selectedTagID != uuid.Nil) {
		return tagsDetails
	}
	return tagsList
}

// ── Left pane: list ─────────────────────────────────────────────────────────

func (p *Project) renderTagListColumn() app.UI {
	rows := p.renderTagRows()
	if len(rows) == 0 {
		rows = []app.UI{app.Div().
			Attr("data-tags-empty", "1").
			Style("padding", "8px 0").
			Style("font-size", "13px").
			Style("color", "var(--text-muted)").
			Text("No tags yet: create one to get started.")}
	}
	return app.Div().
		Attr("data-tags-list", "true").
		Attr("data-tag", tagDragRoot).
		Attr("data-dragging", uiutil.FlagAttr(p.draggingTag)).
		Body(
			app.Div().
				Attr("data-tags-header", "true").
				Style("display", "flex").
				Style("align-items", "center").
				Style("gap", "8px").
				Style("margin-bottom", "4px").
				Body(
					app.H3().
						Style("margin", "0").
						Style("font-size", "13px").
						Style("font-weight", "600").
						Style("color", "var(--text)").
						Style("text-transform", "uppercase").
						Style("letter-spacing", "0.5px").
						Text("Tags"),
					app.Div().Style("flex", "1"),
					uiutil.IconButton(uiutil.IconPlus(), "ok", p.content != nil,
						"Create a Tag", uiutil.ButtonPage,
						func(ctx app.Context, _ app.Event) { p.startTagCreation(ctx) }).
						Attr("data-tag-create", "1"),
				),
			app.Div().
				Attr("data-tags-rows", "true").
				Attr("role", "listbox").
				Attr("aria-label", "Tags").
				TabIndex(0).
				OnKeyDown(p.onTagsKey).
				Body(rows...),
		)
}

// renderTagRows is the rows of the Tags in the person's order (task 102).
func (p *Project) renderTagRows() []app.UI {
	shown := p.shownTags()
	rows := make([]app.UI, len(shown))
	for i, t := range shown {
		rows[i] = p.renderTagRow(i, t)
	}
	return rows
}

// renderTagRow is one Tag of the list: the handle its order is arranged by, its
// name, its type and supplier and its description, the row lit while it is the
// one shown (task 102).
func (p *Project) renderTagRow(index int, t apiv0.TagResponse) app.UI {
	id := t.ID
	active := p.selectedTagID == id
	// go-app keeps a handler of the same func literal on a reused element:
	// scoped by what the handlers capture, a row never acts on the Tag it
	// showed before the list changed.
	scope := id.String() + "/" + t.Name + "/" + strconv.Itoa(index)

	var content app.UI
	if p.editingTagID == id {
		content = app.Input().
			Attr("data-tag-name-input", "1").
			Type("text").
			Value(p.editingTagName).
			Placeholder("Name").
			AutoFocus(true).
			Style("flex", "1").
			Style("min-width", "0").
			Style("box-sizing", "border-box").
			Style("padding", "5px 7px").
			Style("font-size", "14px").
			Style("border", "1px solid var(--accent)").
			Style("border-radius", "4px").
			Style("background", "var(--input-bg)").
			Style("color", "var(--text)").
			OnInput(func(ctx app.Context, e app.Event) {
				p.editingTagName = ctx.JSSrc().Get("value").String()
			}, app.EventScope(scope+"/name")).
			OnBlur(func(ctx app.Context, e app.Event) {
				p.commitTagEdit(ctx)
			}, app.EventScope(scope+"/blur")).
			OnKeyDown(func(ctx app.Context, e app.Event) {
				switch e.Get("key").String() {
				case "Enter":
					p.commitTagEdit(ctx)
				case "Escape":
					p.editingTagID = uuid.Nil
					p.editingTagName = ""
				}
			}, app.EventScope(scope+"/key"))
	} else {
		facts := t.Type
		if t.SupplierDeviceID != nil {
			facts += " · " + p.deviceName(*t.SupplierDeviceID)
		}
		lines := []app.UI{
			app.Span().
				Attr("data-tag-name", "1").
				Style("font-size", "14px").
				Style("font-weight", "600").
				Style("overflow", "hidden").
				Style("text-overflow", "ellipsis").
				Style("white-space", "nowrap").
				Text(t.Name),
			app.Span().
				Attr("data-tag-facts", "1").
				Style("font-size", "11px").
				Style("color", "var(--text-muted)").
				Text(facts),
		}
		if t.Description != "" {
			lines = append(lines, app.Span().
				Attr("data-tag-description", "1").
				Style("font-size", "11px").
				Style("color", "var(--text-muted)").
				Style("overflow", "hidden").
				Style("text-overflow", "ellipsis").
				Style("white-space", "nowrap").
				Text(t.Description))
		}
		content = app.Div().
			Style("display", "flex").
			Style("flex-direction", "column").
			Style("gap", "2px").
			Style("flex", "1").
			Style("min-width", "0").
			Body(lines...)
	}

	body := []app.UI{}
	if p.sortableTags() {
		body = append(body, p.renderTagGrip(index, t))
	} else {
		body = append(body, app.Span().Attr("data-tag-grip-space", "1"))
	}
	body = append(body, content)

	row := app.Div().
		Attr("data-tag-row", id.String()).
		Attr("data-tag-index", strconv.Itoa(index)).
		Attr("role", "option").
		Attr("aria-selected", uiutil.BoolAttr(active)).
		Attr("data-selected", uiutil.FlagAttr(active)).
		Style("display", "flex").
		Style("align-items", "center").
		Style("gap", "8px").
		Style("box-sizing", "border-box").
		Style("min-height", "40px").
		Style("padding", "4px 6px").
		Style("margin-bottom", "2px").
		Style("border-bottom", "1px solid var(--border)").
		Style("border-radius", "4px").
		Style("cursor", "pointer").
		Style("user-select", "none")
	if active {
		row = row.
			Style("background", "var(--accent)").
			Style("color", "var(--accent-text)")
	}
	row = row.
		OnClick(func(ctx app.Context, e app.Event) {
			p.selectTag(ctx, id)
		}, app.EventScope(scope)).
		OnDblClick(func(ctx app.Context, e app.Event) {
			p.startEditingTag(id, t.Name)
		}, app.EventScope(scope+"/dbl")).
		OnDragOver(func(ctx app.Context, e app.Event) {
			e.PreventDefault()
		}).
		OnDrop(func(ctx app.Context, e app.Event) {
			e.PreventDefault()
			from := p.dragFromTag
			p.dragFromTag, p.draggingTag = -1, false
			if from >= 0 {
				p.moveTag(ctx, from, index)
			}
			ctx.Update()
		}, app.EventScope("drop-tag/"+id.String()+"/"+strconv.Itoa(index)))
	return row.Body(body...)
}

// renderTagGrip is the handle a drag of the row starts on: the browser's own on
// a desktop screen, a pointer on a phone (task 102). Its click is not a click
// on the row, so a drag never opens the Tag.
func (p *Project) renderTagGrip(index int, t apiv0.TagResponse) app.UI {
	id := t.ID
	return app.Span().
		Attr("data-tag-grip", "1").
		Attr("title", "Drag to reorder").
		Draggable(true).
		OnClick(func(ctx app.Context, e app.Event) {
			e.StopImmediatePropagation()
		}, app.EventScope("grip-tag/"+id.String()+"/"+strconv.Itoa(index))).
		OnDragStart(func(ctx app.Context, e app.Event) {
			p.dragFromTag, p.draggingTag = index, true
			data := e.Get("dataTransfer")
			data.Set("effectAllowed", "move")
			data.Call("setData", "text/plain", id.String())
			ctx.Update()
		}, app.EventScope("tag-drag-start/"+id.String()+"/"+strconv.Itoa(index))).
		OnDragEnd(func(ctx app.Context, _ app.Event) {
			p.dragFromTag, p.draggingTag = -1, false
			ctx.Update()
		}, app.EventScope("tag-drag-end/"+id.String()+"/"+strconv.Itoa(index))).
		Body(uiutil.IconGrip())
}

// deviceName is the name of the Project's Device with the ID; the ID itself
// for one the list does not hold (a Device deleted elsewhere).
func (p *Project) deviceName(deviceID uuid.UUID) string {
	for _, d := range p.devices {
		if d.ID == deviceID {
			return d.Name
		}
	}
	return deviceID.String()
}

// ── Right pane: properties ──────────────────────────────────────────────────

// renderTagDetails is the right pane of the page: the form of the tag chosen or
// the form of a new one (task 98). A phone's way back is the panel's arrow, as
// it is on every page (task 102).
func (p *Project) renderTagDetails() app.UI {
	return app.Div().
		Attr("data-tags-details", "true").
		Body(p.renderTagPropertiesPanel())
}

func (p *Project) renderTagPropertiesPanel() app.UI {
	if p.creatingTag {
		return p.renderTagCreateForm()
	}
	if p.selectedTagID == uuid.Nil {
		return app.Div().
			Style("flex", "1").
			Style("display", "flex").
			Style("align-items", "center").
			Style("justify-content", "center").
			Style("color", "var(--text-muted)").
			Style("font-size", "14px").
			Body(app.Text("Select a tag or create a new one."))
	}

	selected, _ := p.findTag(p.selectedTagID)
	return app.Div().
		Attr("data-tag-properties", "1").
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("gap", "12px").
		Style("padding", "4px 0").
		Body(
			app.H3().Style("margin", "0 0 4px 0").Text("Tag Properties"),
			p.renderTagField("Name", app.Input().
				Attr("data-tag-field", "name").
				Type("text").
				Value(p.tagEdit.name).
				OnInput(func(ctx app.Context, e app.Event) {
					p.tagEdit.name = ctx.JSSrc().Get("value").String()
				}, app.EventScope("tag-edit/name")).
				OnBlur(func(ctx app.Context, e app.Event) {
					p.saveTagProperties(ctx)
				}, app.EventScope("tag-edit/name/blur")).
				OnKeyDown(func(ctx app.Context, e app.Event) {
					if e.Get("key").String() == "Enter" {
						p.saveTagProperties(ctx)
					}
				}, app.EventScope("tag-edit/name/key"))),
			p.renderTagField("Description", app.Textarea().
				Attr("data-tag-field", "description").
				Style("min-height", "60px").
				Style("resize", "vertical").
				Text(p.tagEdit.description).
				OnInput(func(ctx app.Context, e app.Event) {
					p.tagEdit.description = ctx.JSSrc().Get("value").String()
				}, app.EventScope("tag-edit/description")).
				OnBlur(func(ctx app.Context, e app.Event) {
					p.saveTagProperties(ctx)
				}, app.EventScope("tag-edit/description/blur"))),
			p.renderTagField("Type", p.renderTagTypeSelect(p.tagEdit.tagType, func(value string) {
				p.tagEdit.tagType = value
			}, "tag-edit/type")),
			p.renderTagField("Supplier", p.renderTagSupplierSelect(p.tagEdit.supplierID, func(value string) {
				p.tagEdit.supplierID = value
			}, "tag-edit/supplier")),
			p.renderTagPropRow("Value", selected.Value),
			p.renderTagPropRow("Quality", selected.Quality),
			p.renderTagDanger(selected),
		)
}

// renderTagField is a labelled field of the Tag form.
func (p *Project) renderTagField(label string, field app.UI) app.UI {
	return app.Div().
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("gap", "4px").
		Body(
			app.Label().Style("font-size", "12px").Style("color", "var(--text-2)").Text(label),
			field,
		)
}

func (p *Project) renderTagPropRow(label, value string) app.UI {
	return app.Div().
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("gap", "2px").
		Body(
			app.Div().
				Style("font-size", "11px").
				Style("color", "var(--text-3)").
				Style("text-transform", "uppercase").
				Style("letter-spacing", "0.04em").
				Text(label),
			app.Div().
				Style("font-size", "14px").
				Style("color", "var(--text)").
				Text(value),
		)
}

// renderTagDanger is Delete, set apart from the fields by a line, as the
// details of a Scene carry theirs: a line, a trash icon and the confirmation
// that asks for the Tag's name (task 102).
func (p *Project) renderTagDanger(selected apiv0.TagResponse) app.UI {
	return app.Div().
		Attr("data-tag-danger", "1").
		Body(
			app.Div().
				Style("padding-top", "12px").
				Style("border-top", "1px solid var(--border)").
				Style("font-size", "12px").
				Style("color", "var(--text-muted)").
				Style("margin-bottom", "8px").
				Text("Delete this Tag"),
			uiutil.DeleteIconButton("Delete the Tag", true,
				func(ctx app.Context, _ app.Event) {
					p.startDeleteTag(ctx)
				}).
				Attr("data-tag-delete", "1"),
		)
}

// renderTagTypeSelect is the choice of the Tag's TagType.
func (p *Project) renderTagTypeSelect(current string, onChange func(string), scope string) app.UI {
	options := make([]app.UI, len(tagTypes))
	for i, t := range tagTypes {
		opt := app.Option().Value(t).Text(t)
		if t == current {
			opt = opt.Selected(true)
		}
		options[i] = opt
	}
	return app.Select().
		Attr("data-tag-field", "type").
		OnChange(func(ctx app.Context, e app.Event) {
			onChange(ctx.JSSrc().Get("value").String())
			p.saveTagProperties(ctx)
		}, app.EventScope(scope)).
		Body(options...)
}

// renderTagSupplierSelect is the choice of the Device that supplies the Tag:
// people, or one of the Project's Devices (task 102).
func (p *Project) renderTagSupplierSelect(current string, onChange func(string), scope string) app.UI {
	none := app.Option().Value("").Text("People write the value")
	if current == "" {
		none = none.Selected(true)
	}
	options := []app.UI{none}
	known := false
	for _, d := range p.devices {
		opt := app.Option().Value(d.ID.String()).Text(d.Name)
		if d.ID.String() == current {
			opt = opt.Selected(true)
			known = true
		}
		options = append(options, opt)
	}
	// A supplier the Device list does not hold (deleted elsewhere, or the list
	// not read yet) stays chosen rather than silently dropped.
	if current != "" && !known {
		options = append(options, app.Option().Value(current).Selected(true).Text(current))
	}
	return app.Select().
		Attr("data-tag-field", "supplier").
		OnChange(func(ctx app.Context, e app.Event) {
			onChange(ctx.JSSrc().Get("value").String())
			p.saveTagProperties(ctx)
		}, app.EventScope(scope)).
		Body(options...)
}

// renderTagCreateForm is the form of a new Tag: its name, its description, its
// type and its supplier (task 102).
func (p *Project) renderTagCreateForm() app.UI {
	supplier := ""
	if p.newTagSupplierID != uuid.Nil {
		supplier = p.newTagSupplierID.String()
	}
	return app.Div().
		Attr("data-tag-create-form", "1").
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("gap", "16px").
		Style("padding", "4px 0").
		Style("max-width", "320px").
		Body(
			app.H3().Style("margin", "0 0 4px 0").Text("New Tag"),
			p.renderTagField("Name", app.Input().
				Type("text").
				Value(p.newTagName).
				AutoFocus(true).
				OnInput(func(ctx app.Context, e app.Event) {
					p.newTagName = ctx.JSSrc().Get("value").String()
				}, app.EventScope("tag-new/name"))),
			p.renderTagField("Description", app.Textarea().
				Style("min-height", "60px").
				Style("resize", "vertical").
				Text(p.newTagDescription).
				OnInput(func(ctx app.Context, e app.Event) {
					p.newTagDescription = ctx.JSSrc().Get("value").String()
				}, app.EventScope("tag-new/description"))),
			p.renderTagField("Type", p.renderTagTypeSelect(p.newTagType, func(value string) {
				p.newTagType = value
			}, "tag-new/type")),
			p.renderTagField("Supplier", p.renderTagSupplierSelect(supplier, func(value string) {
				p.newTagSupplierID = parsedUUID(value)
			}, "tag-new/supplier")),
			app.Div().
				Style("display", "flex").
				Style("gap", "8px").
				Body(
					// The dialog's primary and secondary actions: their own
					// large metric and the solid accent, not a page/bar/row
					// action, so they stay outside uiutil.Button (task 80).
					app.Button().
						Style("padding", "6px 18px").
						Style("font-size", "13px").
						Style("cursor", "pointer").
						Style("border", "1px solid var(--accent)").
						Style("border-radius", "4px").
						Style("background", "var(--accent)").
						Style("color", "var(--accent-text)").
						Text("Create").
						OnClick(func(ctx app.Context, e app.Event) {
							p.createTag(ctx)
						}),
					app.Button().
						Style("padding", "6px 18px").
						Style("font-size", "13px").
						Style("cursor", "pointer").
						Style("border", "1px solid var(--border-input)").
						Style("border-radius", "4px").
						Style("background", "var(--bg)").
						Text("Cancel").
						OnClick(func(ctx app.Context, e app.Event) {
							p.cancelTagCreation()
						}),
				),
		)
}

// parsedUUID parses a field of the form that names an ID; an empty or invalid
// value is the zero UUID (no Device).
func parsedUUID(value string) uuid.UUID {
	parsed, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil
	}
	return parsed
}
