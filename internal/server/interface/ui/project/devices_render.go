package project

import (
	"strconv"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// The panes of the Devices page: the list of the Devices, or the card of the
// one chosen. On a desktop screen both are shown and the pane only says which
// one a phone would show.
const (
	devicesList    = "list"
	devicesDetails = "details"
)

// renderDevicesPage is the Devices page of the Project mode (task 66_2): the
// list of the Devices — the name, the protocol and the comment —, the tokens
// of the Devices the Draft no longer holds, and the card of the selected
// Device, or the form of a new one.
func (p *Project) renderDevicesPage() app.UI {
	return app.Div().
		Attr("data-devices-page", "true").
		Attr("data-screen", p.devicesScreenName()).
		Body(
			app.Style().Text(devicesPageCSS),
			p.renderDeviceListColumn(),
			p.renderDeviceDetails(),
			p.renderTokenSecret(),
		)
}

// devicesScreenName is the pane a phone shows: the card whenever there is
// something to show there.
func (p *Project) devicesScreenName() string {
	if p.devicesScreen == devicesDetails && (p.creatingDevice || p.selectedDeviceID != uuid.Nil) {
		return devicesDetails
	}
	return devicesList
}

// ── Left pane: list ─────────────────────────────────────────────────────────

func (p *Project) renderDeviceListColumn() app.UI {
	rows := p.renderDeviceRows()
	if len(rows) == 0 {
		rows = []app.UI{app.Div().
			Attr("data-devices-empty", "1").
			Style("padding", "8px 0").
			Style("font-size", "13px").
			Style("color", "var(--text-muted)").
			Text("No devices yet: create one to get started.")}
	}
	return app.Div().
		Attr("data-devices-list", "true").
		Body(
			app.Div().
				Attr("data-devices-header", "true").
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
						Text("Devices"),
					app.Div().Style("flex", "1"),
					uiutil.IconButton(uiutil.IconPlus(), "ok", p.content != nil,
						"Create a Device", uiutil.ButtonPage,
						func(ctx app.Context, _ app.Event) { p.startDeviceCreation(ctx) }).
						Attr("data-device-create", "1"),
				),
			app.Div().
				Attr("data-devices-rows", "true").
				Attr("role", "listbox").
				Attr("aria-label", "Devices").
				Body(rows...),
			p.renderOrphanTokens(),
		)
}

// renderDeviceRows is the rows of the Devices, by name without a letter case.
func (p *Project) renderDeviceRows() []app.UI {
	shown := p.sortedDevices()
	rows := make([]app.UI, len(shown))
	for i, d := range shown {
		rows[i] = p.renderDeviceRow(i, d)
	}
	return rows
}

// renderDeviceRow is one Device of the list: its name, its protocol and its
// comment, the row lit while it is the one shown. A click selects it, a
// double click renames it in place, as a Tag's row does.
func (p *Project) renderDeviceRow(index int, d apiv0.DeviceResponse) app.UI {
	id := d.ID
	active := p.selectedDeviceID == id
	// go-app keeps a handler of the same func literal on a reused element:
	// scoped by what the handlers capture, a row never acts on the Device it
	// showed before the list changed.
	scope := id.String() + "/" + d.Name + "/" + strconv.Itoa(index)

	var content app.UI
	if p.editingDeviceID == id {
		content = app.Input().
			Attr("data-device-name-input", "1").
			Type("text").
			Value(p.editingDeviceName).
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
				p.editingDeviceName = ctx.JSSrc().Get("value").String()
			}, app.EventScope(scope+"/name")).
			OnBlur(func(ctx app.Context, e app.Event) {
				p.commitDeviceEdit(ctx)
			}, app.EventScope(scope+"/blur")).
			OnKeyDown(func(ctx app.Context, e app.Event) {
				switch e.Get("key").String() {
				case "Enter":
					p.commitDeviceEdit(ctx)
				case "Escape":
					p.editingDeviceID = uuid.Nil
					p.editingDeviceName = ""
				}
			}, app.EventScope(scope+"/key"))
	} else {
		lines := []app.UI{
			app.Span().
				Attr("data-device-name", "1").
				Style("font-size", "14px").
				Style("font-weight", "600").
				Style("overflow", "hidden").
				Style("text-overflow", "ellipsis").
				Style("white-space", "nowrap").
				Text(d.Name),
			app.Span().
				Attr("data-device-facts", "1").
				Style("font-size", "11px").
				Style("color", "var(--text-muted)").
				Text(d.Protocol),
		}
		if d.Comment != "" {
			lines = append(lines, app.Span().
				Attr("data-device-comment", "1").
				Style("font-size", "11px").
				Style("color", "var(--text-muted)").
				Style("overflow", "hidden").
				Style("text-overflow", "ellipsis").
				Style("white-space", "nowrap").
				Text(d.Comment))
		}
		content = app.Div().
			Style("display", "flex").
			Style("flex-direction", "column").
			Style("gap", "2px").
			Style("flex", "1").
			Style("min-width", "0").
			Body(lines...)
	}

	row := app.Div().
		Attr("data-device-row", id.String()).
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
		OnClick(func(ctx app.Context, e app.Event) {
			p.selectDevice(ctx, id)
		}, app.EventScope(scope)).
		OnDblClick(func(ctx app.Context, e app.Event) {
			p.startEditingDevice(id, d.Name)
		}, app.EventScope(scope+"/dbl")).
		Body(content)
}

// renderOrphanTokens is the group «Device not in the Draft»: the tokens of
// the Devices the Draft no longer holds, which act until revoked. With none,
// the group is not drawn.
func (p *Project) renderOrphanTokens() app.UI {
	orphans := p.orphanTokens()
	if len(orphans) == 0 {
		return app.Div()
	}
	rows := make([]app.UI, len(orphans))
	for i, token := range orphans {
		id := token.DeviceID
		rows[i] = app.Div().
			Attr("data-orphan-token", token.Fingerprint).
			Style("display", "flex").
			Style("align-items", "center").
			Style("gap", "8px").
			Style("min-height", "32px").
			Style("padding", "4px 0").
			Style("border-bottom", "1px solid var(--border)").
			Body(
				app.Div().
					Style("display", "flex").
					Style("flex-direction", "column").
					Style("flex", "1").
					Style("min-width", "0").
					Body(
						app.Span().
							Style("font-size", "13px").
							Style("font-weight", "600").
							Text(token.Fingerprint),
						app.Span().
							Style("font-size", "11px").
							Style("color", "var(--text-muted)").
							Text("Issued "+uiutil.FormatTime(token.IssuedAt)),
					),
				uiutil.Button("Revoke", "error", p.content != nil,
					"Revoke the token", uiutil.ButtonRow,
					func(ctx app.Context, _ app.Event) { p.startRevokeToken(ctx, id) },
					app.EventScope("orphan-revoke/"+id.String())).
					Attr("data-orphan-revoke", "1"),
			)
	}
	return app.Div().
		Attr("data-device-orphans", "1").
		Style("margin-top", "16px").
		Body(
			app.H4().
				Style("margin", "0 0 4px 0").
				Style("font-size", "12px").
				Style("font-weight", "600").
				Style("color", "var(--text)").
				Text("Device not in the Draft"),
			app.Div().
				Style("font-size", "11px").
				Style("color", "var(--text-muted)").
				Style("margin-bottom", "4px").
				Text("These tokens belong to Devices the Draft no longer holds; they act until revoked."),
			app.Div().Body(rows...),
		)
}

// ── Right pane: card ────────────────────────────────────────────────────────

// renderDeviceDetails is the right pane of the page: the card of the Device
// chosen or the form of a new one. A phone's way back is the panel's arrow,
// as it is on every page.
func (p *Project) renderDeviceDetails() app.UI {
	return app.Div().
		Attr("data-devices-details", "true").
		Body(p.renderDeviceCard())
}

func (p *Project) renderDeviceCard() app.UI {
	if p.creatingDevice {
		return p.renderDeviceCreateForm()
	}
	if p.selectedDeviceID == uuid.Nil {
		return app.Div().
			Style("flex", "1").
			Style("display", "flex").
			Style("align-items", "center").
			Style("justify-content", "center").
			Style("color", "var(--text-muted)").
			Style("font-size", "14px").
			Body(app.Text("Select a device or create a new one."))
	}
	selected, ok := p.findDevice(p.selectedDeviceID)
	if !ok {
		return app.Div()
	}
	return app.Div().
		Attr("data-device-properties", "1").
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("gap", "12px").
		Style("padding", "4px 0").
		Style("max-width", "560px").
		Body(
			app.H3().Style("margin", "0 0 4px 0").Text("Device Properties"),
			p.renderDeviceNameField(selected),
			p.renderDeviceCommentField(selected),
			p.renderDevicePropRow("Protocol", selected.Protocol),
			p.renderDeviceEditError(),
			p.renderDeviceConfig(selected),
			p.renderDeviceToken(selected),
			p.renderDeviceDanger(selected),
		)
}

// renderDeviceNameField is the card's name, edited in place: a blur, an Enter
// or the tick — shown while the text differs from the server's — writes the
// whole Device in one request.
func (p *Project) renderDeviceNameField(selected apiv0.DeviceResponse) app.UI {
	return p.renderDeviceField("Name", p.deviceEdit.name != selected.Name,
		app.Input().
			Attr("data-device-field", "name").
			Type("text").
			Value(p.deviceEdit.name).
			OnInput(func(ctx app.Context, e app.Event) {
				p.deviceEdit.name = ctx.JSSrc().Get("value").String()
			}, app.EventScope("device-edit/name")).
			OnBlur(func(ctx app.Context, e app.Event) {
				p.saveDeviceProperties(ctx)
			}, app.EventScope("device-edit/name/blur")).
			OnKeyDown(func(ctx app.Context, e app.Event) {
				if e.Get("key").String() == "Enter" {
					p.saveDeviceProperties(ctx)
				}
			}, app.EventScope("device-edit/name/key")),
		"device-edit/name/ok", "data-device-name-ok")
}

// renderDeviceCommentField is the card's comment: a blur, a Ctrl/Cmd+Enter or
// the tick writes the whole Device in one request.
func (p *Project) renderDeviceCommentField(selected apiv0.DeviceResponse) app.UI {
	return p.renderDeviceField("Comment", p.deviceEdit.comment != selected.Comment,
		app.Textarea().
			Attr("data-device-field", "comment").
			Style("min-height", "60px").
			Style("resize", "vertical").
			Text(p.deviceEdit.comment).
			OnInput(func(ctx app.Context, e app.Event) {
				p.deviceEdit.comment = ctx.JSSrc().Get("value").String()
			}, app.EventScope("device-edit/comment")).
			OnBlur(func(ctx app.Context, e app.Event) {
				p.saveDeviceProperties(ctx)
			}, app.EventScope("device-edit/comment/blur")).
			OnKeyDown(func(ctx app.Context, e app.Event) {
				if e.Get("key").String() == "Enter" && (e.Get("ctrlKey").Bool() || e.Get("metaKey").Bool()) {
					p.saveDeviceProperties(ctx)
				}
			}, app.EventScope("device-edit/comment/key")),
		"device-edit/comment/ok", "data-device-comment-ok")
}

// renderDeviceField is a labelled field of the card with the tick that saves
// it, shown while the text differs from the server's.
func (p *Project) renderDeviceField(label string, dirty bool, field app.UI, scope, tickAttr string) app.UI {
	labelRow := []app.UI{
		app.Label().Style("font-size", "12px").Style("color", "var(--text-2)").Text(label),
	}
	if dirty {
		labelRow = append(labelRow,
			uiutil.IconButton(uiutil.IconCheck(), "ok", true, "Save the "+label, uiutil.ButtonPage,
				func(ctx app.Context, _ app.Event) { p.saveDeviceProperties(ctx) }, app.EventScope(scope)).
				Attr(tickAttr, "1"))
	}
	return app.Div().
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("gap", "4px").
		Body(
			app.Div().
				Style("display", "flex").
				Style("align-items", "center").
				Style("gap", "6px").
				Body(labelRow...),
			field,
		)
}

func (p *Project) renderDevicePropRow(label, value string) app.UI {
	return app.Div().
		Attr("data-device-protocol", "1").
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

// renderDeviceEditError is the server's refusal of a write of the card, under
// the field that was being written, the text kept.
func (p *Project) renderDeviceEditError() app.UI {
	if p.deviceEditError == "" {
		return app.Div()
	}
	return app.Div().
		Attr("data-device-edit-error", "1").
		Attr("role", "alert").
		Style("color", "var(--error)").
		Style("font-size", "12px").
		Text(p.deviceEditError)
}

// ── Device Token ────────────────────────────────────────────────────────────

// renderDeviceToken is the Device Token block of the card: «No token» and the
// green Issue while the Device has none, or the fingerprint, the day of the
// issue and the Rotate and Revoke buttons (task 66_2).
func (p *Project) renderDeviceToken(selected apiv0.DeviceResponse) app.UI {
	block := app.Div().
		Attr("data-device-token", "1").
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("gap", "6px").
		Style("padding-top", "12px").
		Style("border-top", "1px solid var(--border)")
	head := app.Div().
		Style("font-size", "12px").
		Style("color", "var(--text-muted)").
		Text("Device Token")
	token, ok := p.deviceToken(selected.ID)
	if !ok {
		return block.Body(
			head,
			app.Div().
				Style("display", "flex").
				Style("align-items", "center").
				Style("gap", "10px").
				Body(
					app.Span().
						Attr("data-token-none", "1").
						Style("font-size", "13px").
						Style("color", "var(--text-muted)").
						Text("No token"),
					uiutil.Button("Issue", "ok", p.content != nil,
						"Issue a Device Token", uiutil.ButtonPage,
						func(ctx app.Context, _ app.Event) { p.issueToken(ctx) },
						app.EventScope("token-issue/"+selected.ID.String())).
						Attr("data-token-issue", "1"),
				),
		)
	}
	return block.Body(
		head,
		app.Div().
			Style("display", "flex").
			Style("align-items", "center").
			Style("gap", "10px").
			Style("flex-wrap", "wrap").
			Body(
				app.Span().
					Attr("data-token-fingerprint", "1").
					Style("font-size", "13px").
					Style("font-weight", "600").
					Text(token.Fingerprint),
				app.Span().
					Attr("data-token-issued", "1").
					Style("font-size", "11px").
					Style("color", "var(--text-muted)").
					Text("Issued "+uiutil.FormatTime(token.IssuedAt)),
				uiutil.Button("Rotate", "", p.content != nil,
					"Rotate the Device Token", uiutil.ButtonPage,
					func(ctx app.Context, _ app.Event) { p.startRotateToken(ctx) },
					app.EventScope("token-rotate/"+selected.ID.String())).
					Attr("data-token-rotate", "1"),
				uiutil.Button("Revoke", "error", p.content != nil,
					"Revoke the Device Token", uiutil.ButtonPage,
					func(ctx app.Context, _ app.Event) { p.startRevokeToken(ctx, selected.ID) },
					app.EventScope("token-revoke/"+selected.ID.String())).
					Attr("data-token-revoke", "1"),
			),
	)
}

// renderTokenSecret is the window that shows the secret an Issue or a Rotate
// answered, once: the field read-only with the text selected, the Copy button
// and the warning that it is not shown again. The secret lives in the state
// of the window alone: closing it drops the secret (task 66_2).
func (p *Project) renderTokenSecret() app.UI {
	if p.tokenSecret == "" {
		return app.Div()
	}
	return app.Div().
		Attr("data-token-secret", "1").
		Style("position", "fixed").
		Style("inset", "0").
		Style("z-index", "80").
		Style("display", "flex").
		Style("align-items", "center").
		Style("justify-content", "center").
		Style("padding", "16px").
		Style("background", "rgba(0, 0, 0, 0.45)").
		Body(
			app.Div().
				Attr("data-token-secret-dialog", "1").
				Attr("role", "dialog").
				Attr("aria-modal", "true").
				Attr("aria-label", "The Device Token").
				Style("width", "100%").
				Style("max-width", "460px").
				Style("box-sizing", "border-box").
				Style("padding", "16px").
				Style("border", "1px solid var(--border)").
				Style("border-radius", "8px").
				Style("background", "var(--bg-elevated)").
				Style("box-shadow", "0 12px 40px rgba(0,0,0,0.35)").
				Style("font-size", "13px").
				Body(
					app.H3().
						Style("margin", "0 0 8px 0").
						Style("font-size", "15px").
						Text("The Device Token"),
					app.Div().
						Style("font-size", "12px").
						Style("color", "var(--text-2)").
						Style("margin-bottom", "8px").
						Text("It is not shown again."),
					app.Input().
						Attr("data-token-secret-value", "1").
						Type("text").
						Value(p.tokenSecret).
						ReadOnly(true).
						AutoFocus(true).
						Style("box-sizing", "border-box").
						Style("width", "100%").
						Style("padding", "6px 8px").
						Style("font-size", "13px").
						Style("border", "1px solid var(--border-input)").
						Style("border-radius", "4px").
						Style("background", "var(--input-bg)").
						Style("color", "var(--text)").
						OnFocus(func(ctx app.Context, e app.Event) {
							ctx.JSSrc().Call("select")
						}, app.EventScope("token-secret/focus")).
						OnClick(func(ctx app.Context, e app.Event) {
							ctx.JSSrc().Call("select")
						}, app.EventScope("token-secret/click")),
					app.Div().
						Style("display", "flex").
						Style("justify-content", "flex-end").
						Style("gap", "8px").
						Style("margin-top", "16px").
						Body(
							uiutil.Button("Copy", "ok", true,
								"Copy the token to the clipboard", uiutil.ButtonPage,
								func(ctx app.Context, _ app.Event) { p.copyTokenSecret(ctx) },
								app.EventScope("token-secret/copy")).
								Attr("data-token-secret-copy", "1"),
							uiutil.Button("Close", "", true,
								"Close; the token is not shown again", uiutil.ButtonPage,
								func(ctx app.Context, _ app.Event) { p.closeTokenSecret(ctx) },
								app.EventScope("token-secret/close")).
								Attr("data-token-secret-close", "1"),
						),
				),
		)
}

// ── Create and Delete ───────────────────────────────────────────────────────

// renderDeviceCreateForm is the form of a new Device: its name, its comment
// and its protocol — one choice so far (task 66_2).
func (p *Project) renderDeviceCreateForm() app.UI {
	protocols := []app.UI{
		app.Option().Value("simulation").Selected(p.newDeviceProtocol == "simulation").Text("simulation"),
	}
	return app.Div().
		Attr("data-device-create-form", "1").
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("gap", "16px").
		Style("padding", "4px 0").
		Style("max-width", "320px").
		Body(
			app.H3().Style("margin", "0 0 4px 0").Text("New Device"),
			app.Div().
				Style("display", "flex").
				Style("flex-direction", "column").
				Style("gap", "4px").
				Body(
					app.Label().Style("font-size", "12px").Style("color", "var(--text-2)").Text("Name"),
					app.Input().
						Attr("data-device-field", "name").
						Type("text").
						Value(p.newDeviceName).
						AutoFocus(true).
						OnInput(func(ctx app.Context, e app.Event) {
							p.newDeviceName = ctx.JSSrc().Get("value").String()
							p.newDeviceNameError = ""
						}, app.EventScope("device-new/name")),
					p.renderDeviceCreateNameError(),
				),
			app.Div().
				Style("display", "flex").
				Style("flex-direction", "column").
				Style("gap", "4px").
				Body(
					app.Label().Style("font-size", "12px").Style("color", "var(--text-2)").Text("Comment"),
					app.Textarea().
						Attr("data-device-field", "comment").
						Style("min-height", "60px").
						Style("resize", "vertical").
						Text(p.newDeviceComment).
						OnInput(func(ctx app.Context, e app.Event) {
							p.newDeviceComment = ctx.JSSrc().Get("value").String()
						}, app.EventScope("device-new/comment")),
				),
			app.Div().
				Style("display", "flex").
				Style("flex-direction", "column").
				Style("gap", "4px").
				Body(
					app.Label().Style("font-size", "12px").Style("color", "var(--text-2)").Text("Protocol"),
					app.Select().
						Attr("data-device-field", "protocol").
						OnChange(func(ctx app.Context, e app.Event) {
							p.newDeviceProtocol = ctx.JSSrc().Get("value").String()
						}, app.EventScope("device-new/protocol")).
						Body(protocols...),
				),
			p.renderDeviceCreateError(),
			app.Div().
				Style("display", "flex").
				Style("gap", "8px").
				Body(
					// The dialog's primary and secondary actions: their own
					// large metric and the solid accent, not a page/bar/row
					// action, so they stay outside uiutil.Button (task 80).
					app.Button().
						Attr("data-device-create-ok", "1").
						Style("padding", "6px 18px").
						Style("font-size", "13px").
						Style("cursor", "pointer").
						Style("border", "1px solid var(--accent)").
						Style("border-radius", "4px").
						Style("background", "var(--accent)").
						Style("color", "var(--accent-text)").
						Text("Create").
						OnClick(func(ctx app.Context, e app.Event) {
							p.createDevice(ctx)
						}),
					app.Button().
						Attr("data-device-create-cancel", "1").
						Style("padding", "6px 18px").
						Style("font-size", "13px").
						Style("cursor", "pointer").
						Style("border", "1px solid var(--border-input)").
						Style("border-radius", "4px").
						Style("background", "var(--bg)").
						Text("Cancel").
						OnClick(func(ctx app.Context, e app.Event) {
							p.cancelDeviceCreation()
						}),
				),
		)
}

// renderDeviceCreateNameError is the refusal of the creation under the name:
// a Device of that name already stands in the project.
func (p *Project) renderDeviceCreateNameError() app.UI {
	if p.newDeviceNameError == "" {
		return app.Div()
	}
	return app.Div().
		Attr("data-device-name-error", "1").
		Attr("role", "alert").
		Style("color", "var(--error)").
		Style("font-size", "12px").
		Text(p.newDeviceNameError)
}

// renderDeviceCreateError is the server's refusal of the creation under the
// form, the text kept.
func (p *Project) renderDeviceCreateError() app.UI {
	if p.newDeviceError == "" {
		return app.Div()
	}
	return app.Div().
		Attr("data-device-create-error", "1").
		Attr("role", "alert").
		Style("color", "var(--error)").
		Style("font-size", "12px").
		Text(p.newDeviceError)
}

// renderDeviceDanger is Delete, set apart from the blocks by a line: a trash
// icon and the confirmation that asks for the Device's name (ADR 0027).
func (p *Project) renderDeviceDanger(selected apiv0.DeviceResponse) app.UI {
	return app.Div().
		Attr("data-device-danger", "1").
		Body(
			app.Div().
				Style("padding-top", "12px").
				Style("border-top", "1px solid var(--border)").
				Style("font-size", "12px").
				Style("color", "var(--text-muted)").
				Style("margin-bottom", "8px").
				Text("Delete this Device"),
			uiutil.DeleteIconButton("Delete the Device", true,
				func(ctx app.Context, _ app.Event) {
					p.startDeleteDevice(ctx)
				}).
				Attr("data-device-delete", "1"),
		)
}
