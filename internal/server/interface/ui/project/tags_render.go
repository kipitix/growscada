package project

import (
	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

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

// renderTagsPage is the Tags page of the Project mode (task 98): the list of
// the tags with Create and Delete, and the properties of the selected tag, or
// the form of a new one. The page took the place of the Scenes/Tags sub-tabs,
// so the scenes are the screen without one.
func (p *Project) renderTagsPage() app.UI {
	return app.Div().
		Attr("data-tags-page", "true").
		Attr("data-screen", p.tagsScreenName()).
		Body(
			app.Style().Text(tagsPageCSS),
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
	return app.Div().
		Attr("data-tags-list", "true").
		Body(
			app.H3().Style("margin", "0 0 8px 0").Text("Tags"),
			p.renderTagListButtons(),
			app.Div().
				Attr("data-tags-rows", "true").
				Body(p.renderTagList()),
		)
}

func (p *Project) renderTagListButtons() app.UI {
	deleteDisabled := p.selectedTagID == uuid.Nil || p.creatingTag

	deleteBtn := uiutil.Button("Delete", "error", !deleteDisabled, "", uiutil.ButtonSmall,
		func(ctx app.Context, e app.Event) {
			if !app.Window().Call("confirm", "Are you sure you want to delete?").Bool() {
				return
			}
			p.deleteTag(ctx)
		})

	createBtn := uiutil.Button("Create", "accent", !p.creatingTag, "", uiutil.ButtonSmall,
		func(ctx app.Context, e app.Event) {
			p.startTagCreation(ctx)
		})

	return app.Div().
		Style("display", "flex").
		Style("gap", "4px").
		Style("margin-bottom", "4px").
		Body(createBtn, deleteBtn)
}

func (p *Project) renderTagList() app.UI {
	tags := p.tags.List()
	if len(tags) == 0 {
		return app.Div().Style("font-size", "13px").Style("color", "var(--text-muted)").Text("No tags.")
	}

	items := make([]app.UI, len(tags))
	for i, t := range tags {
		id := t.ID
		name := t.Name
		tagType := t.Type
		var item app.HTMLDiv = app.Div().
			Attr("data-tag-row", id.String()).
			Style("padding", "6px 8px").
			Style("cursor", "pointer").
			Style("border-radius", "4px").
			Style("font-size", "13px").
			Body(
				app.Div().Text(name),
				app.Div().Style("font-size", "11px").Style("opacity", "0.65").Text(tagType),
			).
			OnClick(func(ctx app.Context, e app.Event) {
				p.selectTag(ctx, id)
			}, app.EventScope(id.String()))
		if p.selectedTagID == id {
			item = item.Style("background", "var(--accent)").Style("color", "var(--accent-text)")
		} else {
			item = item.Style("color", "var(--text)")
		}
		items[i] = item
	}
	return app.Div().Body(items...)
}

// ── Right pane: properties ──────────────────────────────────────────────────

// renderTagDetails is the right pane of the page: the way back to the list on a
// phone, then the properties of the tag chosen or the form of a new one
// (task 98).
func (p *Project) renderTagDetails() app.UI {
	return app.Div().
		Attr("data-tags-details", "true").
		Body(
			app.Div().
				Attr("data-tags-back", "true").
				Body(uiutil.PanelBackArrow("Back to the tags", func(ctx app.Context, e app.Event) {
					p.backToTagList()
				})),
			p.renderTagPropertiesPanel(),
		)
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
		Style("flex", "1").
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("gap", "12px").
		Style("padding", "4px 0").
		Body(
			app.H3().Style("margin", "0 0 4px 0").Text("Tag Properties"),
			p.renderTagPropRow("Name", selected.Name),
			p.renderTagPropRow("Type", selected.Type),
			p.renderTagPropRow("Value", selected.Value),
			p.renderTagPropRow("Quality", selected.Quality),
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

func (p *Project) renderTagCreateForm() app.UI {
	typeOptions := make([]app.UI, len(tagTypes))
	for i, t := range tagTypes {
		opt := app.Option().Value(t).Text(t)
		if t == p.newTagType {
			opt = opt.Selected(true)
		}
		typeOptions[i] = opt
	}

	return app.Div().
		Style("flex", "1").
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("gap", "16px").
		Style("padding", "4px 0").
		Style("max-width", "320px").
		Body(
			app.H3().Style("margin", "0 0 4px 0").Text("New Tag"),
			app.Div().
				Style("display", "flex").
				Style("flex-direction", "column").
				Style("gap", "4px").
				Body(
					app.Label().Style("font-size", "12px").Style("color", "var(--text-2)").Text("Name"),
					app.Input().
						Type("text").
						Value(p.newTagName).
						AutoFocus(true).
						Style("font-size", "14px").
						Style("padding", "5px 8px").
						Style("border", "1px solid var(--border-input)").
						Style("border-radius", "4px").
						Style("width", "100%").
						Style("box-sizing", "border-box").
						OnInput(func(ctx app.Context, e app.Event) {
							p.newTagName = ctx.JSSrc().Get("value").String()
						}),
				),
			app.Div().
				Style("display", "flex").
				Style("flex-direction", "column").
				Style("gap", "4px").
				Body(
					app.Label().Style("font-size", "12px").Style("color", "var(--text-2)").Text("Type"),
					app.Select().
						Style("font-size", "14px").
						Style("padding", "5px 8px").
						Style("border", "1px solid var(--border-input)").
						Style("border-radius", "4px").
						Style("width", "100%").
						Style("box-sizing", "border-box").
						OnChange(func(ctx app.Context, e app.Event) {
							p.newTagType = ctx.JSSrc().Get("value").String()
						}).
						Body(typeOptions...),
				),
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
