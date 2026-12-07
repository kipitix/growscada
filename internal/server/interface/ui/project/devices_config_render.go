package project

import (
	"bytes"
	"encoding/json"
	"strconv"

	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// renderDeviceConfig is the Configuration block of the card (task 66_2): for
// the simulation protocol a table of rows, one Tag each; a config the form
// cannot represent — another protocol's, an unknown pattern kind, a field it
// does not know — is shown read-only as JSON and is never sent, so the form
// never silently loses what it does not understand.
func (p *Project) renderDeviceConfig(selected apiv0.DeviceResponse) app.UI {
	block := app.Div().
		Attr("data-device-config", "1").
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("gap", "6px").
		Style("padding-top", "12px").
		Style("border-top", "1px solid var(--border)")
	head := app.Div().
		Style("font-size", "12px").
		Style("color", "var(--text-muted)").
		Text("Configuration")
	if selected.Protocol != "simulation" || !p.configReadable {
		return block.Body(head, p.renderDeviceConfigJSON(selected))
	}
	rows := make([]app.UI, len(p.configRows))
	for i := range p.configRows {
		rows[i] = p.renderConfigRow(selected, i)
	}
	return block.Body(
		head,
		app.Div().
			Attr("data-config-rows", "1").
			Style("display", "flex").
			Style("flex-direction", "column").
			Style("gap", "8px").
			Body(rows...),
		p.renderConfigAddRow(),
		p.renderConfigError(),
		app.Div().
			Attr("data-config-note", "1").
			Style("font-size", "11px").
			Style("color", "var(--text-muted)").
			Text("The Gateway writes a Tag only when this Device supplies it; the supplier is set on the Tags page."),
	)
}

// renderDeviceConfigJSON is the config the form cannot represent, read-only.
func (p *Project) renderDeviceConfigJSON(selected apiv0.DeviceResponse) app.UI {
	pretty := string(selected.Config)
	var out bytes.Buffer
	if err := json.Indent(&out, selected.Config, "", "  "); err == nil {
		pretty = out.String()
	}
	return app.Pre().
		Attr("data-config-readonly", "1").
		Style("margin", "0").
		Style("padding", "8px").
		Style("font-size", "12px").
		Style("border", "1px solid var(--border)").
		Style("border-radius", "4px").
		Style("background", "var(--input-bg)").
		Style("color", "var(--text)").
		Style("overflow-x", "auto").
		Text(pretty)
}

// renderConfigAddRow is the "+" that opens an empty row at the bottom; it
// hides while one is open.
func (p *Project) renderConfigAddRow() app.UI {
	if p.addingConfigRow {
		return app.Div()
	}
	return app.Div().
		Style("display", "flex").
		Style("justify-content", "flex-start").
		Body(
			uiutil.IconButton(uiutil.IconPlus(), "ok", p.content != nil,
				"Add a Tag to the configuration", uiutil.ButtonPage,
				func(ctx app.Context, _ app.Event) { p.startAddConfigRow(ctx) }).
				Attr("data-config-add", "1"),
		)
}

// renderConfigError is the server's refusal of a write of the configuration,
// under the table, the text kept.
func (p *Project) renderConfigError() app.UI {
	if p.configError == "" {
		return app.Div()
	}
	return app.Div().
		Attr("data-config-error", "1").
		Attr("role", "alert").
		Style("color", "var(--error)").
		Style("font-size", "12px").
		Text(p.configError)
}

// renderConfigRow is one Tag of the configuration: the choice of the Tag with
// its type and supplier in the caption, the interval, the kind of the pattern
// and the fields of that kind. A change of a field of an existing row sends
// the whole config on blur or change; the row the "+" opened waits for its
// tick.
func (p *Project) renderConfigRow(selected apiv0.DeviceResponse, index int) app.UI {
	row := p.configRows[index]
	scope := "config/" + strconv.Itoa(index) + "/" + row.kind
	adding := p.addingConfigRow && index == len(p.configRows)-1

	fields := []app.UI{
		app.Div().
			Style("display", "flex").
			Style("flex-direction", "column").
			Style("gap", "2px").
			Body(
				p.renderConfigTagSelect(selected, index, row, scope),
				p.renderConfigSupplier(selected, row, scope),
			),
		app.Div().
			Style("display", "flex").
			Style("flex-direction", "column").
			Style("gap", "2px").
			Body(
				app.Label().Style("font-size", "11px").Style("color", "var(--text-3)").Text("Interval"),
				app.Input().
					Attr("data-config-interval", strconv.Itoa(index)).
					Type("text").
					Value(row.interval).
					Placeholder("500ms").
					OnInput(func(ctx app.Context, e app.Event) {
						p.configRows[index].interval = ctx.JSSrc().Get("value").String()
					}, app.EventScope(scope+"/interval")).
					OnBlur(func(ctx app.Context, e app.Event) {
						p.commitConfigField(ctx, index)
					}, app.EventScope(scope+"/interval/blur")),
			),
		app.Div().
			Style("display", "flex").
			Style("flex-direction", "column").
			Style("gap", "2px").
			Body(
				app.Label().Style("font-size", "11px").Style("color", "var(--text-3)").Text("Pattern"),
				p.renderConfigKindSelect(index, row, scope),
			),
	}
	for _, field := range simPatternFields[row.kind] {
		fields = append(fields, p.renderConfigField(index, row, field, scope))
	}

	actions := []app.UI{}
	if adding {
		actions = append(actions,
			uiutil.IconButton(uiutil.IconCheck(), "ok", true,
				"Add the row to the configuration", uiutil.ButtonPage,
				func(ctx app.Context, _ app.Event) { p.commitConfigRow(ctx) },
				app.EventScope(scope+"/ok")).
				Attr("data-config-row-ok", "1"),
			uiutil.IconButton(uiutil.IconClose(), "", true,
				"Drop the row without a request", uiutil.ButtonPage,
				func(ctx app.Context, _ app.Event) { p.cancelAddConfigRow(ctx) },
				app.EventScope(scope+"/cancel")).
				Attr("data-config-row-cancel", "1"),
		)
	} else {
		actions = append(actions,
			uiutil.DeleteIconButton("Remove the row from the configuration", true,
				func(ctx app.Context, _ app.Event) { p.startRemoveConfigRow(ctx, index) },
				app.EventScope(scope+"/delete")).
				Attr("data-config-row-delete", "1"),
		)
	}

	return app.Div().
		Attr("data-config-row", strconv.Itoa(index)).
		Style("display", "flex").
		Style("align-items", "flex-start").
		Style("gap", "8px").
		Style("flex-wrap", "wrap").
		Style("padding", "8px").
		Style("border", "1px solid var(--border)").
		Style("border-radius", "4px").
		Body(
			app.Div().
				Style("display", "flex").
				Style("align-items", "flex-end").
				Style("gap", "8px").
				Style("flex-wrap", "wrap").
				Style("flex", "1").
				Style("min-width", "0").
				Body(fields...),
			app.Div().
				Style("display", "flex").
				Style("align-items", "center").
				Style("gap", "4px").
				Body(actions...),
		)
}

// renderConfigTagSelect is the choice of the Tag the row names: every Tag of
// the project, its type and its supplier in the caption. A row that names none
// — the one the "+" opened — shows an empty choice, not the first Tag the
// browser would pick without one. The form never changes the supplier.
func (p *Project) renderConfigTagSelect(selected apiv0.DeviceResponse, index int, row simConfigRow, scope string) app.UI {
	options := []app.UI{}
	known := false
	for _, t := range p.tags.List() {
		caption := t.Name + " — " + t.Type + " · " + p.supplierCaption(t)
		opt := app.Option().Value(t.ID.String()).Text(caption)
		if t.Name == row.tag {
			opt = opt.Selected(true)
			known = true
		}
		options = append(options, opt)
	}
	switch {
	case row.tag == "":
		options = append([]app.UI{app.Option().Value("").Selected(true).Text("Choose a Tag")}, options...)
	case !known:
		// A Tag the project no longer holds stays named by the row rather than
		// silently dropped.
		options = append([]app.UI{app.Option().Value("").Selected(true).Text(row.tag)}, options...)
	}
	return app.Select().
		Attr("data-config-tag", strconv.Itoa(index)).
		OnChange(func(ctx app.Context, e app.Event) {
			p.configTagChosen(ctx, index, uiutil.ParseID(ctx.JSSrc().Get("value").String()))
		}, app.EventScope(scope+"/tag")).
		Body(options...)
}

// supplierCaption is the supplier of a Tag as the row's captions write it:
// the Device that supplies it, or the people.
func (p *Project) supplierCaption(t apiv0.TagResponse) string {
	if t.SupplierDeviceID == nil {
		return "people"
	}
	return "supplied by " + p.deviceName(*t.SupplierDeviceID)
}

// renderConfigSupplier is the caption under the Tag's choice — its type and
// its supplier —, a link to the Tag on the Tags page when the supplier is not
// this Device.
func (p *Project) renderConfigSupplier(selected apiv0.DeviceResponse, row simConfigRow, scope string) app.UI {
	t, ok := p.findTagByName(row.tag)
	if !ok {
		return app.Div()
	}
	facts := t.Type + " · "
	if t.SupplierDeviceID != nil && *t.SupplierDeviceID == selected.ID {
		return app.Span().
			Attr("data-config-supplier", "1").
			Style("font-size", "11px").
			Style("color", "var(--text-muted)").
			Text(facts + "supplied by this Device")
	}
	tagID := t.ID
	return app.Span().
		Attr("data-config-supplier", "1").
		Style("font-size", "11px").
		Style("color", "var(--text-muted)").
		Body(
			app.Text(facts),
			app.A().
				Attr("data-config-supplier-link", "1").
				Attr("href", "#").
				Style("color", "var(--accent)").
				Text(p.supplierCaption(t)).
				OnClick(func(ctx app.Context, e app.Event) {
					e.PreventDefault()
					p.openTagFromConfig(ctx, tagID)
				}, app.EventScope(scope+"/supplier")),
		)
}

// findTagByName is the Tag of the project with the name; false if there is
// none.
func (p *Project) findTagByName(name string) (apiv0.TagResponse, bool) {
	for _, t := range p.tags.List() {
		if t.Name == name {
			return t, true
		}
	}
	return apiv0.TagResponse{}, false
}

// renderConfigKindSelect is the choice of the pattern's kind; a change keeps
// the fields the kinds share and drops the rest.
func (p *Project) renderConfigKindSelect(index int, row simConfigRow, scope string) app.UI {
	options := make([]app.UI, len(simPatternKinds))
	for i, kind := range simPatternKinds {
		opt := app.Option().Value(kind).Text(kind)
		if kind == row.kind {
			opt = opt.Selected(true)
		}
		options[i] = opt
	}
	return app.Select().
		Attr("data-config-kind", strconv.Itoa(index)).
		OnChange(func(ctx app.Context, e app.Event) {
			p.configKindChosen(ctx, index, ctx.JSSrc().Get("value").String())
		}, app.EventScope(scope+"/kind")).
		Body(options...)
}

// renderConfigField is one field of the row's pattern: a text, an empty
// optional one left out of the JSON, an empty required one sent as it is for
// the server to refuse.
func (p *Project) renderConfigField(index int, row simConfigRow, field simField, scope string) app.UI {
	name := field.name
	placeholder := name
	if field.optional {
		placeholder = name + " (optional)"
	}
	if name == "values" {
		placeholder = "values, comma separated"
	}
	return app.Div().
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("gap", "2px").
		Body(
			app.Label().Style("font-size", "11px").Style("color", "var(--text-3)").Text(name),
			app.Input().
				Attr("data-config-field", strconv.Itoa(index)+"/"+name).
				Type("text").
				Value(row.fields[name]).
				Placeholder(placeholder).
				OnInput(func(ctx app.Context, e app.Event) {
					p.configRows[index].fields[name] = ctx.JSSrc().Get("value").String()
				}, app.EventScope(scope+"/"+name)).
				OnBlur(func(ctx app.Context, e app.Event) {
					p.commitConfigField(ctx, index)
				}, app.EventScope(scope+"/"+name+"/blur")),
		)
}
