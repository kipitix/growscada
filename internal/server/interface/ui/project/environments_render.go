package project

import (
	"strconv"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// The panes of the Environments page: the list of the Environments, or the
// card of the one chosen. On a desktop screen both are shown and the pane only
// says which one a phone would show (task 66_3).
const (
	environmentsList    = "list"
	environmentsDetails = "details"
)

// renderEnvironmentsPage is the Environments page of the Project mode (task
// 66_3): the list of the Environments — the name and the comment —, the pairs
// of the selected one with their connection parameters, and its card.
func (p *Project) renderEnvironmentsPage() app.UI {
	return app.Div().
		Attr("data-environments-page", "true").
		Attr("data-screen", p.environmentsScreenName()).
		Body(
			app.Style().Text(environmentsPageCSS),
			p.renderEnvironmentListColumn(),
			p.renderEnvironmentDetails(),
		)
}

// environmentsScreenName is the pane a phone shows: the card whenever there is
// something to show there.
func (p *Project) environmentsScreenName() string {
	if p.environmentsScreen == environmentsDetails && (p.creatingEnvironment || p.selectedEnvironmentID != uuid.Nil) {
		return environmentsDetails
	}
	return environmentsList
}

// ── Left pane: list ─────────────────────────────────────────────────────────

func (p *Project) renderEnvironmentListColumn() app.UI {
	rows := p.renderEnvironmentRows()
	if len(rows) == 0 {
		rows = []app.UI{app.Div().
			Attr("data-environments-empty", "1").
			Style("padding", "8px 0").
			Style("font-size", "13px").
			Style("color", "var(--text-muted)").
			Text("No environments yet: create one to get started.")}
	}
	return app.Div().
		Attr("data-environments-list", "true").
		Body(
			app.Div().
				Attr("data-environments-header", "true").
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
						Text("Environments"),
					app.Div().Style("flex", "1"),
					uiutil.IconButton(uiutil.IconPlus(), "ok", p.content != nil,
						"Create an Environment", uiutil.ButtonPage,
						func(ctx app.Context, _ app.Event) { p.startEnvironmentCreation(ctx) }).
						Attr("data-environment-create", "1"),
				),
			app.Div().
				Attr("data-environments-rows", "true").
				Attr("role", "listbox").
				Attr("aria-label", "Environments").
				Body(rows...),
		)
}

// renderEnvironmentRows is the rows of the Environments, by name without a
// letter case.
func (p *Project) renderEnvironmentRows() []app.UI {
	shown := p.sortedEnvironments()
	rows := make([]app.UI, len(shown))
	for i, e := range shown {
		rows[i] = p.renderEnvironmentRow(i, e)
	}
	return rows
}

// renderEnvironmentRow is one Environment of the list: its name and its
// comment, the row lit while it is the one shown. A click selects it; the list
// has no grip, the Environments have no order of their own.
func (p *Project) renderEnvironmentRow(index int, environment apiv0.EnvironmentResponse) app.UI {
	active := p.selectedEnvironmentID == environment.ID
	// go-app keeps a handler of the same func literal on a reused element:
	// scoped by what the handlers capture, a row never acts on the Environment
	// it showed before the list changed.
	scope := environment.ID.String() + "/" + environment.Name + "/" + strconv.Itoa(index)

	lines := []app.UI{
		app.Span().
			Attr("data-environment-name", "1").
			Style("font-size", "14px").
			Style("font-weight", "600").
			Style("overflow", "hidden").
			Style("text-overflow", "ellipsis").
			Style("white-space", "nowrap").
			Text(environment.Name),
	}
	if environment.Comment != "" {
		lines = append(lines, app.Span().
			Attr("data-environment-comment", "1").
			Style("font-size", "11px").
			Style("color", "var(--text-muted)").
			Style("overflow", "hidden").
			Style("text-overflow", "ellipsis").
			Style("white-space", "nowrap").
			Text(environment.Comment))
	}

	row := app.Div().
		Attr("data-environment-row", environment.ID.String()).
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
	return row.
		OnClick(func(ctx app.Context, _ app.Event) {
			p.selectEnvironment(ctx, environment.ID)
		}, app.EventScope(scope)).
		Body(app.Div().
			Style("display", "flex").
			Style("flex-direction", "column").
			Style("gap", "2px").
			Style("flex", "1").
			Style("min-width", "0").
			Body(lines...))
}

// ── Right pane: card ────────────────────────────────────────────────────────

// renderEnvironmentDetails is the right pane of the page: the card of the
// Environment chosen or the form of a new one. A phone's way back is the
// panel's arrow, as it is on every page.
func (p *Project) renderEnvironmentDetails() app.UI {
	return app.Div().
		Attr("data-environments-details", "true").
		Body(p.renderEnvironmentCard())
}

func (p *Project) renderEnvironmentCard() app.UI {
	if p.creatingEnvironment {
		return p.renderEnvironmentCreateForm()
	}
	if p.selectedEnvironmentID == uuid.Nil {
		return app.Div().
			Style("flex", "1").
			Style("display", "flex").
			Style("align-items", "center").
			Style("justify-content", "center").
			Style("color", "var(--text-muted)").
			Style("font-size", "14px").
			Body(app.Text("Select an environment or create a new one."))
	}
	selected, ok := p.findEnvironment(p.selectedEnvironmentID)
	if !ok {
		return app.Div()
	}
	return app.Div().
		Attr("data-environment-properties", "1").
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("gap", "12px").
		Style("padding", "4px 0").
		Style("max-width", "560px").
		Body(
			app.H3().Style("margin", "0 0 4px 0").Text("Environment Properties"),
			p.renderEnvironmentNameField(selected),
			p.renderEnvironmentCommentField(selected),
			p.renderEnvironmentEditError(),
			p.renderEnvironmentDevices(),
			p.renderEnvironmentDanger(),
		)
}

// renderEnvironmentNameField is the card's name, edited in place: a blur, an
// Enter or the tick — shown while the text differs from the server's — writes
// the whole Environment in one request.
func (p *Project) renderEnvironmentNameField(selected apiv0.EnvironmentResponse) app.UI {
	return p.renderEditField("Name", p.environmentEdit.name != selected.Name,
		app.Input().
			Attr("data-environment-field", "name").
			Type("text").
			Value(p.environmentEdit.name).
			OnInput(func(ctx app.Context, e app.Event) {
				p.environmentEdit.name = ctx.JSSrc().Get("value").String()
			}, app.EventScope("environment-edit/name")).
			OnBlur(func(ctx app.Context, e app.Event) {
				p.saveEnvironmentProperties(ctx)
			}, app.EventScope("environment-edit/name/blur")).
			OnKeyDown(func(ctx app.Context, e app.Event) {
				if e.Get("key").String() == "Enter" {
					p.saveEnvironmentProperties(ctx)
				}
			}, app.EventScope("environment-edit/name/key")),
		"environment-edit/name/ok", "data-environment-name-ok", p.saveEnvironmentProperties)
}

// renderEnvironmentCommentField is the card's comment: a blur, a Ctrl/Cmd+Enter
// or the tick writes the whole Environment in one request.
func (p *Project) renderEnvironmentCommentField(selected apiv0.EnvironmentResponse) app.UI {
	return p.renderEditField("Comment", p.environmentEdit.comment != selected.Comment,
		app.Textarea().
			Attr("data-environment-field", "comment").
			Style("min-height", "60px").
			Style("resize", "vertical").
			Text(p.environmentEdit.comment).
			OnInput(func(ctx app.Context, e app.Event) {
				p.environmentEdit.comment = ctx.JSSrc().Get("value").String()
			}, app.EventScope("environment-edit/comment")).
			OnBlur(func(ctx app.Context, e app.Event) {
				p.saveEnvironmentProperties(ctx)
			}, app.EventScope("environment-edit/comment/blur")).
			OnKeyDown(func(ctx app.Context, e app.Event) {
				if e.Get("key").String() == "Enter" && (e.Get("ctrlKey").Bool() || e.Get("metaKey").Bool()) {
					p.saveEnvironmentProperties(ctx)
				}
			}, app.EventScope("environment-edit/comment/key")),
		"environment-edit/comment/ok", "data-environment-comment-ok", p.saveEnvironmentProperties)
}

// renderEnvironmentEditError is the server's refusal of a write of the card,
// under the field that was being written, the text kept.
func (p *Project) renderEnvironmentEditError() app.UI {
	if p.environmentEditError == "" {
		return app.Div()
	}
	return app.Div().
		Attr("data-environment-edit-error", "1").
		Attr("role", "alert").
		Style("color", "var(--error)").
		Style("font-size", "12px").
		Text(p.environmentEditError)
}

// ── Devices in this Environment ─────────────────────────────────────────────

// renderEnvironmentDevices is the block of the pairs of the Environment: the
// Device of each with its protocol and its parameters as JSON, and the "+" that
// adds a Device the Environment does not hold yet (task 66_3).
func (p *Project) renderEnvironmentDevices() app.UI {
	free := p.freeDevices()
	body := []app.UI{}
	switch {
	case !p.environmentDevicesLoaded:
		// Nothing is said before the first answer.
	case len(p.environmentDevices) == 0:
		body = append(body, app.Div().
			Attr("data-environment-devices-empty", "1").
			Style("font-size", "13px").
			Style("color", "var(--text-muted)").
			Text("No devices in this Environment."))
	default:
		for i, pair := range p.environmentDevices {
			body = append(body, p.renderEnvironmentDeviceRow(i, pair))
		}
	}
	if p.addingEnvironmentDevice {
		body = append(body, p.renderEnvironmentDeviceAddRow())
	}
	return app.Div().
		Attr("data-environment-devices", "1").
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("gap", "6px").
		Style("padding-top", "12px").
		Style("border-top", "1px solid var(--border)").
		Body(
			app.Div().
				Style("display", "flex").
				Style("align-items", "center").
				Style("gap", "8px").
				Body(
					app.Div().
						Style("font-size", "12px").
						Style("color", "var(--text-muted)").
						Text("Devices in this Environment"),
					app.Div().Style("flex", "1"),
					uiutil.IconButton(uiutil.IconPlus(), "ok", p.content != nil && len(free) > 0,
						"Add a Device to this Environment", uiutil.ButtonPage,
						func(ctx app.Context, _ app.Event) { p.startAddEnvironmentDevice(ctx) }).
						Attr("data-environment-device-add", "1"),
				),
			app.Div().
				Attr("data-environment-device-rows", "1").
				Body(body...),
		)
}

// renderEnvironmentDeviceRow is one pair: the Device's name and protocol, its
// parameters as JSON with the pencil, and the trash that removes it.
func (p *Project) renderEnvironmentDeviceRow(index int, pair apiv0.EnvironmentDeviceResponse) app.UI {
	deviceID := pair.DeviceID
	scope := deviceID.String() + "/" + strconv.Itoa(index)

	params := app.Div().
		Attr("data-pair-params", "1").
		Style("font-family", "monospace").
		Style("font-size", "12px").
		Style("white-space", "pre-wrap").
		Style("word-break", "break-word").
		Style("color", "var(--text)").
		Text(string(pair.Params))
	editor := app.Div().
		Style("display", "flex").
		Style("align-items", "flex-start").
		Style("gap", "6px").
		Body(
			params,
			uiutil.IconButton(uiutil.IconPencil(), "ghost", p.content != nil,
				"Edit the connection parameters", uiutil.ButtonPage,
				func(ctx app.Context, _ app.Event) { p.startEditingPairParams(ctx, deviceID) },
				app.EventScope("pair-params-edit/"+scope)).
				Attr("data-pair-params-edit", "1"),
		)
	if p.pairEditDeviceID == deviceID {
		editor = app.Div().
			Style("display", "flex").
			Style("flex-direction", "column").
			Style("gap", "4px").
			Body(
				app.Textarea().
					Attr("data-pair-params-input", "1").
					Style("min-height", "72px").
					Style("font-family", "monospace").
					Style("resize", "vertical").
					Text(p.pairParamsText).
					OnInput(func(ctx app.Context, e app.Event) {
						p.pairParamsText = ctx.JSSrc().Get("value").String()
					}, app.EventScope("pair-params/input/"+scope)).
					OnBlur(func(ctx app.Context, e app.Event) {
						p.commitPairParams(ctx)
					}, app.EventScope("pair-params/blur/"+scope)).
					OnKeyDown(func(ctx app.Context, e app.Event) {
						if e.Get("key").String() == "Escape" {
							p.cancelPairParams(ctx)
						}
					}, app.EventScope("pair-params/key/"+scope)),
				app.Div().
					Style("display", "flex").
					Style("align-items", "center").
					Style("gap", "6px").
					Body(
						app.Span().
							Style("font-size", "11px").
							Style("color", "var(--text-muted)").
							Text("The server checks the JSON when the field loses focus."),
						uiutil.IconButton(uiutil.IconClose(), "ghost", true,
							"Drop the edit and keep the server's parameters", uiutil.ButtonPage,
							func(ctx app.Context, _ app.Event) { p.cancelPairParams(ctx) },
							app.EventScope("pair-params-cancel/"+scope)).
							Attr("data-pair-params-cancel", "1"),
					),
			)
	}

	return app.Div().
		Attr("data-environment-device-row", deviceID.String()).
		Style("display", "flex").
		Style("align-items", "flex-start").
		Style("gap", "8px").
		Style("min-height", "32px").
		Style("padding", "4px 0").
		Style("border-bottom", "1px solid var(--border)").
		Body(
			app.Div().
				Style("display", "flex").
				Style("flex-direction", "column").
				Style("gap", "2px").
				Style("flex", "1").
				Style("min-width", "0").
				Body(
					app.Div().
						Style("display", "flex").
						Style("align-items", "baseline").
						Style("gap", "6px").
						Body(
							app.Span().
								Attr("data-pair-device-name", "1").
								Style("font-size", "13px").
								Style("font-weight", "600").
								Text(p.deviceName(deviceID)),
							app.Span().
								Attr("data-pair-device-protocol", "1").
								Style("font-size", "11px").
								Style("color", "var(--text-muted)").
								Text(p.deviceProtocol(deviceID)),
						),
					editor,
					p.renderPairParamsError(deviceID),
				),
			uiutil.DeleteIconButton("Remove the device from this Environment", p.content != nil,
				func(ctx app.Context, _ app.Event) { p.startRemoveEnvironmentDevice(ctx, deviceID) },
				app.EventScope("pair-remove/"+scope)).
				Attr("data-pair-remove", "1"),
		)
}

// renderPairParamsError is the server's refusal of a write of the parameters,
// under the field that was being written, the text kept. Only the pair whose
// editor is open draws it: a refusal is not about the other rows.
func (p *Project) renderPairParamsError(deviceID uuid.UUID) app.UI {
	if p.pairParamsError == "" || p.pairEditDeviceID != deviceID {
		return app.Div()
	}
	return app.Div().
		Attr("data-pair-params-error", "1").
		Attr("role", "alert").
		Style("color", "var(--error)").
		Style("font-size", "12px").
		Text(p.pairParamsError)
}

// renderEnvironmentDeviceAddRow is the row the "+" opened: the choice of a
// Device the Environment does not hold yet, the green tick that adds it with
// empty parameters and the cross that drops the row without a request.
func (p *Project) renderEnvironmentDeviceAddRow() app.UI {
	options := []app.UI{}
	chosen := p.environmentPairDevice()
	for _, d := range p.freeDevices() {
		options = append(options, app.Option().Value(d.ID.String()).Selected(d.ID == chosen).Text(d.Name))
	}
	return app.Div().
		Attr("data-pair-add-row", "1").
		Style("display", "flex").
		Style("align-items", "center").
		Style("gap", "6px").
		Style("padding", "4px 0").
		Body(
			app.Select().
				Attr("data-pair-device", "1").
				OnChange(func(ctx app.Context, e app.Event) {
					p.newEnvironmentDeviceID = uiutil.ParseID(ctx.JSSrc().Get("value").String())
				}, app.EventScope("pair-add/device")).
				Body(options...),
			uiutil.IconButton(uiutil.IconCheck(), "ok", p.content != nil,
				"Add the Device", uiutil.ButtonPage,
				func(ctx app.Context, _ app.Event) { p.commitAddEnvironmentDevice(ctx) },
				app.EventScope("pair-add/ok")).
				Attr("data-pair-add-ok", "1"),
			uiutil.IconButton(uiutil.IconClose(), "", true,
				"Drop the row", uiutil.ButtonPage,
				func(ctx app.Context, _ app.Event) { p.cancelAddEnvironmentDevice(ctx) },
				app.EventScope("pair-add/cancel")).
				Attr("data-pair-add-cancel", "1"),
		)
}

// ── Create and Delete ───────────────────────────────────────────────────────

// renderEnvironmentCreateForm is the form of a new Environment: its name and
// its comment (task 66_3).
func (p *Project) renderEnvironmentCreateForm() app.UI {
	return app.Div().
		Attr("data-environment-create-form", "1").
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("gap", "16px").
		Style("padding", "4px 0").
		Style("max-width", "320px").
		Body(
			app.H3().Style("margin", "0 0 4px 0").Text("New Environment"),
			app.Div().
				Style("display", "flex").
				Style("flex-direction", "column").
				Style("gap", "4px").
				Body(
					app.Label().Style("font-size", "12px").Style("color", "var(--text-2)").Text("Name"),
					app.Input().
						Attr("data-environment-field", "name").
						Type("text").
						Value(p.newEnvironmentName).
						AutoFocus(true).
						OnInput(func(ctx app.Context, e app.Event) {
							p.newEnvironmentName = ctx.JSSrc().Get("value").String()
							p.newEnvironmentNameError = ""
						}, app.EventScope("environment-new/name")),
					p.renderEnvironmentCreateNameError(),
				),
			app.Div().
				Style("display", "flex").
				Style("flex-direction", "column").
				Style("gap", "4px").
				Body(
					app.Label().Style("font-size", "12px").Style("color", "var(--text-2)").Text("Comment"),
					app.Textarea().
						Attr("data-environment-field", "comment").
						Style("min-height", "60px").
						Style("resize", "vertical").
						Text(p.newEnvironmentComment).
						OnInput(func(ctx app.Context, e app.Event) {
							p.newEnvironmentComment = ctx.JSSrc().Get("value").String()
						}, app.EventScope("environment-new/comment")),
				),
			p.renderEnvironmentCreateError(),
			app.Div().
				Style("display", "flex").
				Style("gap", "8px").
				Body(
					// The dialog's primary and secondary actions: their own
					// large metric and the solid accent, not a page/bar/row
					// action, so they stay outside uiutil.Button (task 80).
					app.Button().
						Attr("data-environment-create-ok", "1").
						Style("padding", "6px 18px").
						Style("font-size", "13px").
						Style("cursor", "pointer").
						Style("border", "1px solid var(--accent)").
						Style("border-radius", "4px").
						Style("background", "var(--accent)").
						Style("color", "var(--accent-text)").
						Text("Create").
						OnClick(func(ctx app.Context, e app.Event) {
							p.createEnvironment(ctx)
						}),
					app.Button().
						Attr("data-environment-create-cancel", "1").
						Style("padding", "6px 18px").
						Style("font-size", "13px").
						Style("cursor", "pointer").
						Style("border", "1px solid var(--border-input)").
						Style("border-radius", "4px").
						Style("background", "var(--bg)").
						Text("Cancel").
						OnClick(func(ctx app.Context, e app.Event) {
							p.cancelEnvironmentCreation()
						}),
				),
		)
}

// renderEnvironmentCreateNameError is the refusal of the creation under the
// name: an Environment of that name already stands in the project.
func (p *Project) renderEnvironmentCreateNameError() app.UI {
	if p.newEnvironmentNameError == "" {
		return app.Div()
	}
	return app.Div().
		Attr("data-environment-name-error", "1").
		Attr("role", "alert").
		Style("color", "var(--error)").
		Style("font-size", "12px").
		Text(p.newEnvironmentNameError)
}

// renderEnvironmentCreateError is the server's refusal of the creation under
// the form, the text kept.
func (p *Project) renderEnvironmentCreateError() app.UI {
	if p.newEnvironmentError == "" {
		return app.Div()
	}
	return app.Div().
		Attr("data-environment-create-error", "1").
		Attr("role", "alert").
		Style("color", "var(--error)").
		Style("font-size", "12px").
		Text(p.newEnvironmentError)
}

// renderEnvironmentDanger is Delete, set apart from the blocks by a line: a
// trash icon and the confirmation that asks for the Environment's name (ADR
// 0027), with the rule a refusal states and how many pairs the Environment
// holds.
func (p *Project) renderEnvironmentDanger() app.UI {
	explanation := "An Environment that holds Devices is not deleted: remove its pairs first."
	if p.environmentDevicesLoaded {
		explanation = "This Environment holds " + strconv.Itoa(len(p.environmentDevices)) + " " +
			plurals(len(p.environmentDevices), "device", "devices") + ". " + explanation
	}
	return app.Div().
		Attr("data-environment-danger", "1").
		Body(
			app.Div().
				Style("padding-top", "12px").
				Style("border-top", "1px solid var(--border)").
				Style("font-size", "12px").
				Style("color", "var(--text-muted)").
				Style("margin-bottom", "8px").
				Body(
					app.Div().Text("Delete this Environment"),
					app.Div().
						Attr("data-environment-pair-count", "1").
						Style("margin-top", "2px").
						Text(explanation),
				),
			uiutil.DeleteIconButton("Delete the Environment", p.content != nil,
				func(ctx app.Context, _ app.Event) {
					p.startDeleteEnvironment(ctx)
				}).
				Attr("data-environment-delete", "1"),
		)
}
