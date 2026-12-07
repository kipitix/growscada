package project

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// The operations of the Devices page (task 66_2). Every write of the content
// — a creation, the card, a row of the configuration, a deletion — is one
// request stating the Draft's Version, so one DraftChange (ADR 0016); the
// operations with a token state no Version and write no DraftChange, a token
// is not content (ADR 0004). The server is the only validator: its refusal
// lands under the field or the form, the text kept, and a draft_conflict
// rereads the content and the stack by the mode's general rule.

// selectDevice shows the card of a Device and, on a phone, the pane it is in.
// The card and the configuration's working copy follow the Device the list
// holds.
func (p *Project) selectDevice(ctx app.Context, id uuid.UUID) {
	p.selectedDeviceID = id
	p.creatingDevice = false
	p.devicesScreen = devicesDetails
	p.deviceEditError = ""
	p.syncDeviceEditingFields()
	if d, ok := p.findDevice(id); ok {
		p.syncDeviceConfig(d)
	}
	uiutil.StoreID(ctx, p.selectionKey(deviceIDKey), id)
}

// backToDeviceList returns to the list of the Devices, the pane a phone shows
// alone.
func (p *Project) backToDeviceList() { p.devicesScreen = devicesList }

// startEditingDevice opens the name of a row for an edit in place.
func (p *Project) startEditingDevice(id uuid.UUID, name string) {
	p.editingDeviceID = id
	p.editingDeviceName = name
}

// commitDeviceEdit renames the Device whose row is edited in place: an empty
// or unchanged name only closes the editor.
func (p *Project) commitDeviceEdit(ctx app.Context) {
	if p.editingDeviceID == uuid.Nil {
		return
	}
	id := p.editingDeviceID
	name := strings.TrimSpace(p.editingDeviceName)
	p.editingDeviceID = uuid.Nil
	p.editingDeviceName = ""
	found, ok := p.findDevice(id)
	if !ok || name == "" || name == found.Name {
		return
	}
	if p.selectedDeviceID == id {
		p.deviceEdit.name = name
	}
	p.saveDevice(ctx, found, name, found.Comment, found.Config)
}

// startDeviceCreation opens the form of a new Device; the Draft holds no name
// yet.
func (p *Project) startDeviceCreation(ctx app.Context) {
	p.creatingDevice = true
	p.newDeviceName = "New Device"
	p.newDeviceComment = ""
	p.newDeviceProtocol = "simulation"
	p.newDeviceNameError = ""
	p.newDeviceError = ""
	p.selectedDeviceID = uuid.Nil
	p.deviceEdit = deviceEditFields{}
	p.devicesScreen = devicesDetails
	uiutil.StoreID(ctx, p.selectionKey(deviceIDKey), uuid.Nil)
}

// cancelDeviceCreation drops the form of a new Device and returns to the
// list, the pane a phone showed before it.
func (p *Project) cancelDeviceCreation() {
	p.creatingDevice = false
	p.newDeviceName = ""
	p.newDeviceComment = ""
	p.newDeviceProtocol = ""
	p.newDeviceNameError = ""
	p.newDeviceError = ""
	p.devicesScreen = devicesList
}

// createDevice sends the form of a new Device: the name, the comment and the
// protocol, an empty config and the Version of the Draft. After the creation
// the Device is selected, the form closed and the list reread.
func (p *Project) createDevice(ctx app.Context) {
	p.newDeviceNameError = ""
	p.newDeviceError = ""
	req := apiv0.CreateDeviceRequest{
		Name:     p.newDeviceName,
		Comment:  p.newDeviceComment,
		Protocol: p.newDeviceProtocol,
		Config:   apiv0.JSONObject(`{}`),
		Version:  p.draftVersion(),
	}
	mark := p.markDraft()
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.CreateDeviceResponse, error) {
		return content.CreateDevice(c, req)
	}, func(ctx app.Context, created apiv0.CreateDeviceResponse) {
		p.observeDraftVersion(mark, created.Version)
		p.creatingDevice = false
		p.newDeviceName = ""
		p.newDeviceComment = ""
		p.newDeviceProtocol = ""
		p.selectedDeviceID = created.ID
		p.deviceVersions.Touch(created.ID)
		uiutil.StoreID(ctx, p.selectionKey(deviceIDKey), created.ID)
		p.loadDevices(ctx)
		p.loadDraftState(ctx)
	}, p.rejectedDeviceCreation)
}

// rejectedDeviceCreation is the error handler of a creation: the name taken
// lands under the name, another refusal of the server under the form — the
// text kept —, and a draft_conflict follows the mode's general rule.
func (p *Project) rejectedDeviceCreation(ctx app.Context, err error) {
	if isDraftConflict(err) {
		p.rejectedDraftWrite(ctx, err, p.loadDevices)
		return
	}
	var se *apiclient.StatusError
	if errors.As(err, &se) && se.Problem.Status == 409 {
		p.newDeviceNameError = uiutil.ProblemText(err)
	} else {
		p.newDeviceError = uiutil.ProblemText(err)
	}
	ctx.Update()
}

// saveDeviceProperties writes the card of the selected Device — its name and
// its comment; the protocol is read-only and the config goes as the server
// holds it —, one PUT at the Draft's Version. An unchanged card sends
// nothing, so leaving a field never raises a Version of its own.
func (p *Project) saveDeviceProperties(ctx app.Context) {
	ctx = p.compoCtx
	if p.creatingDevice {
		return
	}
	selected, ok := p.findDevice(p.selectedDeviceID)
	if !ok {
		return
	}
	fields := p.deviceEdit
	if fields == deviceEditFieldsOf(selected) {
		return
	}
	p.saveDevice(ctx, selected, fields.name, fields.comment, selected.Config)
}

// saveDevice states the whole Device in one PUT at the Draft's Version: the
// card and the rename of a row both end here, and the configuration with its
// own encoded config.
func (p *Project) saveDevice(ctx app.Context, d apiv0.DeviceResponse, name, comment string, config apiv0.JSONObject) {
	req := apiv0.UpdateDeviceRequest{
		Name:     name,
		Comment:  comment,
		Protocol: d.Protocol,
		Config:   config,
		Version:  p.draftVersion(),
	}
	mark := p.markDraft()
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.UpdateDeviceResponse, error) {
		return content.UpdateDevice(c, d.ID, req)
	}, func(ctx app.Context, updated apiv0.UpdateDeviceResponse) {
		p.observeDraftVersion(mark, updated.Version)
		p.deviceEditError = ""
		p.loadDevices(ctx)
		p.loadDraftState(ctx)
	}, p.rejectedDeviceCard)
}

// rejectedDeviceCard is the error handler of a write of the card: the refusal
// lands under the field, the text kept; a draft_conflict follows the mode's
// general rule, which rereads the Devices with the Draft's Version.
func (p *Project) rejectedDeviceCard(ctx app.Context, err error) {
	if isDraftConflict(err) {
		p.rejectedDraftWrite(ctx, err, p.loadDevices)
		return
	}
	p.deviceEditError = uiutil.ProblemText(err)
	ctx.Update()
}

// ── Configuration ───────────────────────────────────────────────────────────

// startAddConfigRow opens the empty row at the bottom of the table, whose
// tick sends the config and whose cross closes it without a request.
func (p *Project) startAddConfigRow(ctx app.Context) {
	if p.addingConfigRow {
		return
	}
	p.configRows = append(p.configRows, simConfigRow{kind: "constant", fields: map[string]string{}})
	p.addingConfigRow = true
	p.configError = ""
	ctx.Update()
}

// cancelAddConfigRow drops the row the "+" opened, without a request.
func (p *Project) cancelAddConfigRow(ctx app.Context) {
	if !p.addingConfigRow {
		return
	}
	p.configRows = p.configRows[:len(p.configRows)-1]
	p.addingConfigRow = false
	ctx.Update()
}

// configTagChosen names the Tag of a row: by name, since the JSON names it.
func (p *Project) configTagChosen(ctx app.Context, index int, tagID uuid.UUID) {
	if index < 0 || index >= len(p.configRows) {
		return
	}
	if t, ok := p.findTag(tagID); ok {
		p.configRows[index].tag = t.Name
	}
	if !p.addingConfigRow || index != len(p.configRows)-1 {
		p.commitConfigField(ctx, index)
		return
	}
	ctx.Update()
}

// configKindChosen sets the kind of a row's pattern, keeping the fields the
// kinds share and dropping the rest.
func (p *Project) configKindChosen(ctx app.Context, index int, kind string) {
	if index < 0 || index >= len(p.configRows) {
		return
	}
	fields, ok := simPatternFields[kind]
	if !ok {
		return
	}
	kept := map[string]string{}
	for _, field := range fields {
		if text, had := p.configRows[index].fields[field.name]; had {
			kept[field.name] = text
		}
	}
	p.configRows[index].kind = kind
	p.configRows[index].fields = kept
	if !p.addingConfigRow || index != len(p.configRows)-1 {
		p.commitConfigField(ctx, index)
		return
	}
	ctx.Update()
}

// commitConfigField sends the config when a field of an existing row changed;
// the row the "+" opened waits for its tick, and a blur that changed nothing
// sends nothing. A write of an existing row states the existing rows alone:
// the row still being typed neither blocks the change nor goes without its
// tick.
func (p *Project) commitConfigField(ctx app.Context, index int) {
	ctx = p.compoCtx
	if p.addingConfigRow && index == len(p.configRows)-1 {
		return
	}
	rows := p.configRowsToWrite()
	if !p.configChanged(rows) {
		return
	}
	p.saveDeviceConfig(ctx, rows, false)
}

// commitConfigRow is the tick of the row the "+" opened: it sends the whole
// config, the new row included.
func (p *Project) commitConfigRow(ctx app.Context) {
	if !p.addingConfigRow {
		return
	}
	p.saveDeviceConfig(ctx, p.configRows, true)
}

// configRowsToWrite is the configuration a write states: every row of the
// table, without the row the "+" opened, which leaves with its own tick alone.
func (p *Project) configRowsToWrite() []simConfigRow {
	if p.addingConfigRow && len(p.configRows) > 0 {
		return p.configRows[:len(p.configRows)-1]
	}
	return p.configRows
}

// configChanged reports whether rows differ from the config the selected Device
// carries.
func (p *Project) configChanged(rows []simConfigRow) bool {
	selected, ok := p.findDevice(p.selectedDeviceID)
	if !ok {
		return false
	}
	serverRows, readable := parseSimConfig(selected.Config)
	return !readable || !simConfigRowsEqual(serverRows, rows)
}

// startRemoveConfigRow asks before a row leaves the configuration: the
// removal writes the config without it.
func (p *Project) startRemoveConfigRow(ctx app.Context, index int) {
	if index < 0 || index >= len(p.configRows) {
		return
	}
	row := p.configRows[index]
	p.confirm = uiutil.Confirm{
		Open:      true,
		Danger:    true,
		Label:     "Delete",
		Title:     `Delete the row of "` + row.tag + `" from the configuration?`,
		OnConfirm: func(ctx app.Context) { p.commitRemoveConfigRow(ctx, index) },
		OnCancel: func(ctx app.Context) {
			p.confirm = uiutil.Confirm{}
			ctx.Update()
		},
	}
	ctx.Update()
}

// commitRemoveConfigRow sends the config without the row the confirmation
// named; the row the "+" opened, if any, stays for its own tick.
func (p *Project) commitRemoveConfigRow(ctx app.Context, index int) {
	p.confirm = uiutil.Confirm{}
	if index < 0 || index >= len(p.configRows) {
		ctx.Update()
		return
	}
	p.configRows = append(p.configRows[:index], p.configRows[index+1:]...)
	p.saveDeviceConfig(ctx, p.configRowsToWrite(), false)
}

// saveDeviceConfig sends rows as the whole configuration — one PUT with the
// Version of the Draft, so one DraftChange. sendsPendingRow says whether the
// row the "+" opened goes with them: its own tick does, and closes it. The
// refusal of the server, the only validator, lands under the table, the text
// kept.
func (p *Project) saveDeviceConfig(ctx app.Context, rows []simConfigRow, sendsPendingRow bool) {
	ctx = p.compoCtx
	selected, ok := p.findDevice(p.selectedDeviceID)
	if !ok {
		return
	}
	req := apiv0.UpdateDeviceRequest{
		Name:     selected.Name,
		Comment:  selected.Comment,
		Protocol: selected.Protocol,
		Config:   encodeSimConfig(rows),
		Version:  p.draftVersion(),
	}
	mark := p.markDraft()
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.UpdateDeviceResponse, error) {
		return content.UpdateDevice(c, selected.ID, req)
	}, func(ctx app.Context, updated apiv0.UpdateDeviceResponse) {
		p.observeDraftVersion(mark, updated.Version)
		p.configError = ""
		if sendsPendingRow {
			p.addingConfigRow = false
		}
		p.loadDevices(ctx)
		p.loadDraftState(ctx)
	}, p.rejectedDeviceConfig)
}

// rejectedDeviceConfig is the error handler of a write of the configuration:
// the server's message lands under the table, the text kept; a draft_conflict
// follows the mode's general rule.
func (p *Project) rejectedDeviceConfig(ctx app.Context, err error) {
	if isDraftConflict(err) {
		p.rejectedDraftWrite(ctx, err, p.loadDevices)
		return
	}
	p.configError = uiutil.ProblemText(err)
	ctx.Update()
}

// openTagFromConfig is the supplier's link of a row: the Tags page with this
// Tag selected.
func (p *Project) openTagFromConfig(ctx app.Context, tagID uuid.UUID) {
	p.selectTag(ctx, tagID)
	p.showScreen(ctx, screenTags)
}

// ── Device Token ────────────────────────────────────────────────────────────

// issueToken issues the token of the selected Device; the secret it answers
// is shown once, in its window. A Device another tab gave a token to is a
// 409: the list is reread and the server's message shown.
func (p *Project) issueToken(ctx app.Context) {
	deviceID := p.selectedDeviceID
	if deviceID == uuid.Nil {
		return
	}
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.DeviceTokenResponse, error) {
		return content.IssueDeviceToken(c, deviceID)
	}, func(ctx app.Context, issued apiv0.DeviceTokenResponse) {
		p.tokenSecret = issued.Token
		p.loadDeviceTokens(ctx)
	}, p.rejectedTokenWrite)
}

// startRotateToken asks before the token is replaced: the old one stops
// acting the moment the new one is issued.
func (p *Project) startRotateToken(ctx app.Context) {
	device, ok := p.findDevice(p.selectedDeviceID)
	if !ok {
		return
	}
	p.confirm = uiutil.Confirm{
		Open:  true,
		Label: "Rotate",
		Title: `Rotate the token of "` + device.Name + `"?`,
		Message: "The old token stops acting the moment the new one is issued; " +
			"the new secret is shown once.",
		OnConfirm: func(ctx app.Context) { p.commitRotateToken(ctx, device.ID) },
		OnCancel: func(ctx app.Context) {
			p.confirm = uiutil.Confirm{}
			ctx.Update()
		},
	}
	ctx.Update()
}

// commitRotateToken rotates the token the confirmation named; the new secret
// is shown once.
func (p *Project) commitRotateToken(ctx app.Context, deviceID uuid.UUID) {
	p.confirm = uiutil.Confirm{}
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.DeviceTokenResponse, error) {
		return content.RotateDeviceToken(c, deviceID)
	}, func(ctx app.Context, rotated apiv0.DeviceTokenResponse) {
		p.tokenSecret = rotated.Token
		p.loadDeviceTokens(ctx)
	}, p.rejectedTokenWrite)
}

// startRevokeToken asks before the token of a Device is revoked — from the
// card, or from the group «Device not in the Draft»: the Gateway of the
// Device is refused from that moment on.
func (p *Project) startRevokeToken(ctx app.Context, deviceID uuid.UUID) {
	name := p.deviceName(deviceID)
	p.confirm = uiutil.Confirm{
		Open:   true,
		Danger: true,
		Label:  "Revoke",
		Title:  `Revoke the token of "` + name + `"?`,
		Message: "The Gateway of this Device is refused from this moment on; " +
			"the secret is not shown again.",
		OnConfirm: func(ctx app.Context) { p.commitRevokeToken(ctx, deviceID) },
		OnCancel: func(ctx app.Context) {
			p.confirm = uiutil.Confirm{}
			ctx.Update()
		},
	}
	ctx.Update()
}

// commitRevokeToken revokes the token the confirmation named. A token another
// tab revoked first is a 404: the list is reread and the server's message
// shown.
func (p *Project) commitRevokeToken(ctx app.Context, deviceID uuid.UUID) {
	p.confirm = uiutil.Confirm{}
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.DeviceTokenMetadataResponse, error) {
		return content.RevokeDeviceToken(c, deviceID)
	}, func(ctx app.Context, _ apiv0.DeviceTokenMetadataResponse) {
		p.loadDeviceTokens(ctx)
	}, p.rejectedTokenWrite)
}

// rejectedTokenWrite is the error handler of an operation with a token: the
// list is reread — it may be older than the server's — and the server's
// message shown. The tokens state no Version, so no draft_conflict applies.
func (p *Project) rejectedTokenWrite(ctx app.Context, err error) {
	uiutil.ShowError(ctx, err)
	p.loadDeviceTokens(ctx)
}

// closeTokenSecret closes the window of the secret and drops it: it is never
// shown again and it is never stored.
func (p *Project) closeTokenSecret(ctx app.Context) {
	p.tokenSecret = ""
	ctx.Update()
}

// copyTokenSecret writes the secret to the browser's clipboard; a browser
// that refuses keeps the text selected instead, so it can be copied by hand.
func (p *Project) copyTokenSecret(_ app.Context) {
	if p.tokenSecret == "" {
		return
	}
	if clipboard := app.Window().Get("navigator").Get("clipboard"); clipboard.Truthy() {
		clipboard.Call("writeText", p.tokenSecret)
	}
	selectTokenSecret()
}

// ── Delete ──────────────────────────────────────────────────────────────────

// startDeleteDevice opens the modal confirmation of the selected Device's
// removal: the name is typed there, as it is on every page (ADR 0027). The
// window names the Tags the Device supplies and the rule — a Device that
// supplies a Tag or stands in an Environment is not deleted —, and, when the
// Device has a token, that its Device Token stays until revoked.
func (p *Project) startDeleteDevice(ctx app.Context) {
	device, ok := p.findDevice(p.selectedDeviceID)
	if p.creatingDevice || !ok {
		return
	}
	message := strings.Builder{}
	supplied := p.tagsSuppliedBy(device.ID)
	if len(supplied) > 0 {
		names := make([]string, len(supplied))
		for i, t := range supplied {
			names[i] = t.Name
		}
		message.WriteString("This Device supplies " + strings.Join(names, ", ") + ".\n")
	}
	message.WriteString("A Device that supplies a Tag or stands in an Environment is not deleted: " +
		"remove the supplier on the Tags page and the Device from its Environments.")
	if _, hasToken := p.deviceToken(device.ID); hasToken {
		message.WriteString("\nIts Device Token stays until revoked, " +
			"and the running Deployment keeps the Device until the next Deploy.")
	}
	p.deletingDeviceID = device.ID
	p.confirm = uiutil.Confirm{
		Open:      true,
		Danger:    true,
		Label:     "Delete",
		Title:     `Delete the device "` + device.Name + `"?`,
		Message:   message.String(),
		Name:      device.Name,
		OnInput:   func(_ app.Context, value string) { p.confirm.Value = value },
		OnConfirm: p.commitDeleteDevice,
		OnCancel:  p.cancelDeleteDevice,
	}
	ctx.Update()
}

// cancelDeleteDevice closes the confirmation without a request.
func (p *Project) cancelDeleteDevice(ctx app.Context) {
	p.deletingDeviceID = uuid.Nil
	p.confirm = uiutil.Confirm{}
	ctx.Update()
}

// commitDeleteDevice removes the Device once its name is typed: the server is
// asked only then, and a name that does not match keeps the confirmation
// open.
func (p *Project) commitDeleteDevice(ctx app.Context) {
	if p.deletingDeviceID == uuid.Nil {
		return
	}
	device, ok := p.findDevice(p.deletingDeviceID)
	if !ok {
		p.cancelDeleteDevice(ctx)
		return
	}
	if strings.TrimSpace(p.confirm.Value) != device.Name {
		p.confirm.Error = "The name does not match"
		ctx.Update()
		return
	}
	p.deleteDevice(ctx, device.ID)
}

// deleteDevice sends the deletion at the Draft's Version. After it the
// selection is reset and the Devices and the tokens are reread: the token of
// the deleted Device joins the group «Device not in the Draft».
func (p *Project) deleteDevice(ctx app.Context, deviceID uuid.UUID) {
	mark := p.markDraft()
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.DeviceResponse, error) {
		return content.DeleteDevice(c, deviceID, p.draftVersion())
	}, func(ctx app.Context, deleted apiv0.DeviceResponse) {
		p.observeDraftVersion(mark, deleted.Version)
		p.deletingDeviceID = uuid.Nil
		p.confirm = uiutil.Confirm{}
		if p.selectedDeviceID == deviceID {
			p.selectedDeviceID = uuid.Nil
			p.devicesScreen = devicesList
			p.deviceEdit = deviceEditFields{}
			uiutil.StoreID(ctx, p.selectionKey(deviceIDKey), uuid.Nil)
		}
		p.loadDevices(ctx)
		p.loadDeviceTokens(ctx)
		p.loadDraftState(ctx)
	}, func(ctx app.Context, err error) {
		// A Device still in use keeps the window open, with the server's
		// message in it; a draft_conflict follows the general rule — the
		// content and the stack reread, the text kept —, the window open too.
		if isDraftConflict(err) {
			p.rejectedDraftWrite(ctx, err, p.loadDevices)
			return
		}
		p.confirm.Error = uiutil.ProblemText(err)
		ctx.Update()
	})
}
