package project

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// The operations of the Environments page (task 66_3). Every write of the
// content — an Environment, a pair or its parameters, a deletion — is one
// request stating the Draft's Version, so one DraftChange (ADR 0016). The
// server is the only validator: its refusal lands under the field or the form,
// the text kept, and a draft_conflict rereads the content and the stack by the
// mode's general rule.

// selectEnvironment shows the card of an Environment and, on a phone, the pane
// it is in. The pairs of the Environment chosen are read with it.
func (p *Project) selectEnvironment(ctx app.Context, id uuid.UUID) {
	p.selectedEnvironmentID = id
	p.creatingEnvironment = false
	p.environmentsScreen = environmentsDetails
	p.environmentEditError = ""
	p.pairEditDeviceID, p.pairParamsText, p.pairParamsError = uuid.Nil, "", ""
	p.addingEnvironmentDevice, p.newEnvironmentDeviceID = false, uuid.Nil
	p.environmentDevices, p.environmentDevicesLoaded = nil, false
	p.syncEnvironmentEditingFields()
	p.loadEnvironmentDevices(ctx)
}

// backToEnvironmentList returns to the list of the Environments, the pane a
// phone shows alone.
func (p *Project) backToEnvironmentList() { p.environmentsScreen = environmentsList }

// startEnvironmentCreation opens the form of a new Environment; the Draft holds
// no name yet.
func (p *Project) startEnvironmentCreation(ctx app.Context) {
	p.creatingEnvironment = true
	p.newEnvironmentName = "New Environment"
	p.newEnvironmentComment = ""
	p.newEnvironmentNameError = ""
	p.newEnvironmentError = ""
	p.selectedEnvironmentID = uuid.Nil
	p.environmentEdit = environmentEditFields{}
	p.environmentsScreen = environmentsDetails
	p.environmentDevices, p.environmentDevicesLoaded = nil, false
	p.pairEditDeviceID, p.pairParamsText, p.pairParamsError = uuid.Nil, "", ""
	p.addingEnvironmentDevice, p.newEnvironmentDeviceID = false, uuid.Nil
	ctx.Update()
}

// cancelEnvironmentCreation drops the form of a new Environment and returns to
// the list, the pane a phone showed before it.
func (p *Project) cancelEnvironmentCreation() {
	p.creatingEnvironment = false
	p.newEnvironmentName = ""
	p.newEnvironmentComment = ""
	p.newEnvironmentNameError = ""
	p.newEnvironmentError = ""
	p.environmentsScreen = environmentsList
}

// createEnvironment sends the form of a new Environment — its name, its
// comment and the Version of the Draft. After the creation the Environment is
// selected and the form closed, the list reread.
func (p *Project) createEnvironment(ctx app.Context) {
	p.newEnvironmentNameError = ""
	p.newEnvironmentError = ""
	req := apiv0.CreateEnvironmentRequest{
		Name:    p.newEnvironmentName,
		Comment: p.newEnvironmentComment,
		Version: p.draftVersion(),
	}
	mark := p.markDraft()
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.CreateEnvironmentResponse, error) {
		return content.CreateEnvironment(c, req)
	}, func(ctx app.Context, created apiv0.CreateEnvironmentResponse) {
		p.observeDraftVersion(mark, created.Version)
		p.creatingEnvironment = false
		p.newEnvironmentName = ""
		p.newEnvironmentComment = ""
		p.selectedEnvironmentID = created.ID
		p.environmentsScreen = environmentsDetails
		p.environmentVersions.Touch(created.ID)
		p.syncEnvironmentEditingFields()
		p.environmentDevices, p.environmentDevicesLoaded = nil, false
		p.loadEnvironments(ctx)
		p.loadEnvironmentDevices(ctx)
		p.loadDraftState(ctx)
	}, p.rejectedEnvironmentCreation)
}

// rejectedEnvironmentCreation is the error handler of a creation: the name
// taken lands under the name, another refusal of the server under the form —
// the text kept —, and a draft_conflict follows the mode's general rule.
func (p *Project) rejectedEnvironmentCreation(ctx app.Context, err error) {
	if isDraftConflict(err) {
		p.rejectedDraftWrite(ctx, err, p.loadEnvironments)
		return
	}
	var se *apiclient.StatusError
	if errors.As(err, &se) && se.Problem.Status == 409 {
		p.newEnvironmentNameError = uiutil.ProblemText(err)
	} else {
		p.newEnvironmentError = uiutil.ProblemText(err)
	}
	ctx.Update()
}

// saveEnvironmentProperties writes the card of the selected Environment — its
// name and its comment —, one PUT at the Draft's Version. An unchanged card
// sends nothing, so leaving a field never raises a Version of its own.
func (p *Project) saveEnvironmentProperties(ctx app.Context) {
	ctx = p.compoCtx
	if p.creatingEnvironment {
		return
	}
	selected, ok := p.findEnvironment(p.selectedEnvironmentID)
	if !ok {
		return
	}
	fields := p.environmentEdit
	if fields == environmentEditFieldsOf(selected) {
		return
	}
	p.saveEnvironment(ctx, selected, fields.name, fields.comment)
}

// saveEnvironment states the whole Environment in one PUT at the Draft's
// Version.
func (p *Project) saveEnvironment(ctx app.Context, e apiv0.EnvironmentResponse, name, comment string) {
	req := apiv0.UpdateEnvironmentRequest{
		Name:    name,
		Comment: comment,
		Version: p.draftVersion(),
	}
	mark := p.markDraft()
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.UpdateEnvironmentResponse, error) {
		return content.UpdateEnvironment(c, e.ID, req)
	}, func(ctx app.Context, updated apiv0.UpdateEnvironmentResponse) {
		p.observeDraftVersion(mark, updated.Version)
		p.environmentEditError = ""
		p.loadEnvironments(ctx)
		p.loadDraftState(ctx)
	}, p.rejectedEnvironmentCard)
}

// rejectedEnvironmentCard is the error handler of a write of the card: the
// refusal lands under the field, the text kept; a draft_conflict follows the
// mode's general rule, which rereads the Environments with the Draft's Version.
func (p *Project) rejectedEnvironmentCard(ctx app.Context, err error) {
	if isDraftConflict(err) {
		p.rejectedDraftWrite(ctx, err, p.loadEnvironments)
		return
	}
	p.environmentEditError = uiutil.ProblemText(err)
	ctx.Update()
}

// ── Devices in this Environment ─────────────────────────────────────────────

// startEditingPairParams opens the parameters of a pair for an edit: the text
// is the server's JSON as it came.
func (p *Project) startEditingPairParams(ctx app.Context, deviceID uuid.UUID) {
	pair, ok := p.environmentDevice(deviceID)
	if !ok {
		return
	}
	p.pairEditDeviceID = deviceID
	p.pairParamsText = string(pair.Params)
	p.pairParamsError = ""
	ctx.Update()
}

// commitPairParams sends the parameters as the person typed them — the client
// parses nothing — in one PUT at the Draft's Version. The server's refusal
// lands under the field, the text and the editor kept; an unchanged text closes
// the editor without a request.
func (p *Project) commitPairParams(ctx app.Context) {
	ctx = p.compoCtx
	deviceID := p.pairEditDeviceID
	if deviceID == uuid.Nil || p.selectedEnvironmentID == uuid.Nil {
		return
	}
	pair, ok := p.environmentDevice(deviceID)
	if !ok {
		p.cancelPairParams(ctx)
		return
	}
	if p.pairParamsText == string(pair.Params) {
		p.pairEditDeviceID, p.pairParamsError = uuid.Nil, ""
		ctx.Update()
		return
	}
	environmentID := p.selectedEnvironmentID
	params := []byte(p.pairParamsText)
	version := p.draftVersion()
	mark := p.markDraft()
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.EnvironmentDeviceResponse, error) {
		// The text goes as it was typed: the server refuses a value that is
		// not a JSON object with a 400 (task 66_3).
		return content.PutEnvironmentDeviceParams(c, environmentID, deviceID, params, version)
	}, func(ctx app.Context, updated apiv0.EnvironmentDeviceResponse) {
		p.observeDraftVersion(mark, updated.Version)
		p.pairEditDeviceID, p.pairParamsError = uuid.Nil, ""
		p.loadEnvironmentDevices(ctx)
		p.loadDraftState(ctx)
	}, p.rejectedPairParams)
}

// rejectedPairParams is the error handler of a write of the parameters: the
// server's message lands under the field, the text and the editor kept, and a
// draft_conflict follows the mode's general rule.
func (p *Project) rejectedPairParams(ctx app.Context, err error) {
	if isDraftConflict(err) {
		p.rejectedDraftWrite(ctx, err, p.loadEnvironmentDevices)
		return
	}
	p.pairParamsError = uiutil.ProblemText(err)
	ctx.Update()
}

// cancelPairParams drops the edit of the parameters: Esc and the cross return
// the server's text, and no request is sent.
func (p *Project) cancelPairParams(ctx app.Context) {
	deviceID := p.pairEditDeviceID
	p.pairEditDeviceID, p.pairParamsError = uuid.Nil, ""
	if pair, ok := p.environmentDevice(deviceID); ok {
		p.pairParamsText = string(pair.Params)
	} else {
		p.pairParamsText = ""
	}
	ctx.Update()
}

// startAddEnvironmentDevice opens the row that adds a pair: the Device chosen
// is the first one the Environment does not hold yet. The pairs must have
// answered first: until they do, every Device looks free, and adding one the
// Environment holds already would overwrite its parameters (task 66_3).
func (p *Project) startAddEnvironmentDevice(ctx app.Context) {
	if p.addingEnvironmentDevice || p.selectedEnvironmentID == uuid.Nil || !p.environmentDevicesLoaded {
		return
	}
	p.addingEnvironmentDevice = true
	p.newEnvironmentDeviceID = p.environmentPairDevice()
	ctx.Update()
}

// cancelAddEnvironmentDevice drops the row the "+" opened, without a request.
func (p *Project) cancelAddEnvironmentDevice(ctx app.Context) {
	p.addingEnvironmentDevice, p.newEnvironmentDeviceID = false, uuid.Nil
	ctx.Update()
}

// commitAddEnvironmentDevice adds the pair (Environment, Device) with empty
// parameters and the Version of the Draft. After the addition the row closes
// and the pairs are reread.
func (p *Project) commitAddEnvironmentDevice(ctx app.Context) {
	ctx = p.compoCtx
	environmentID := p.selectedEnvironmentID
	deviceID := p.environmentPairDevice()
	if environmentID == uuid.Nil || deviceID == uuid.Nil {
		return
	}
	req := apiv0.UpdateEnvironmentDeviceRequest{
		Params:  apiv0.JSONObject(`{}`),
		Version: p.draftVersion(),
	}
	mark := p.markDraft()
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.EnvironmentDeviceResponse, error) {
		return content.PutEnvironmentDevice(c, environmentID, deviceID, req)
	}, func(ctx app.Context, added apiv0.EnvironmentDeviceResponse) {
		p.observeDraftVersion(mark, added.Version)
		p.addingEnvironmentDevice, p.newEnvironmentDeviceID = false, uuid.Nil
		p.pairParamsError = ""
		p.loadEnvironmentDevices(ctx)
		p.loadDraftState(ctx)
	}, func(ctx app.Context, err error) {
		if isDraftConflict(err) {
			p.rejectedDraftWrite(ctx, err, p.loadEnvironmentDevices)
			return
		}
		// The row has no text to keep: the server's refusal is a toast, and the
		// rows that may have changed under it are reread.
		uiutil.ShowError(ctx, err)
		p.loadEnvironmentDevices(ctx)
		p.loadDevices(ctx)
	})
}

// startRemoveEnvironmentDevice asks before a pair leaves the Environment: a
// pair is a row of the page, so its window is a yes or no (ADR 0027).
func (p *Project) startRemoveEnvironmentDevice(ctx app.Context, deviceID uuid.UUID) {
	if _, ok := p.environmentDevice(deviceID); !ok {
		return
	}
	environmentID := p.selectedEnvironmentID
	name := p.deviceName(deviceID)
	p.confirm = uiutil.Confirm{
		Open:   true,
		Danger: true,
		Label:  "Delete",
		Title:  `Remove the device "` + name + `" from this Environment?`,
		OnConfirm: func(ctx app.Context) {
			p.commitRemoveEnvironmentDevice(ctx, environmentID, deviceID)
		},
		OnCancel: func(ctx app.Context) {
			p.confirm = uiutil.Confirm{}
			ctx.Update()
		},
	}
	ctx.Update()
}

// commitRemoveEnvironmentDevice removes the pair the confirmation named, at the
// Draft's Version. A refused removal keeps the window open with the server's
// message; a draft_conflict follows the general rule, the window open too.
func (p *Project) commitRemoveEnvironmentDevice(ctx app.Context, environmentID, deviceID uuid.UUID) {
	mark := p.markDraft()
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.EnvironmentDeviceResponse, error) {
		return content.DeleteEnvironmentDevice(c, environmentID, deviceID, p.draftVersion())
	}, func(ctx app.Context, deleted apiv0.EnvironmentDeviceResponse) {
		p.observeDraftVersion(mark, deleted.Version)
		p.confirm = uiutil.Confirm{}
		if p.pairEditDeviceID == deviceID {
			p.pairEditDeviceID, p.pairParamsText, p.pairParamsError = uuid.Nil, "", ""
		}
		p.loadEnvironmentDevices(ctx)
		p.loadDraftState(ctx)
	}, func(ctx app.Context, err error) {
		if isDraftConflict(err) {
			p.rejectedDraftWrite(ctx, err, p.loadEnvironmentDevices)
			return
		}
		p.confirm.Error = uiutil.ProblemText(err)
		ctx.Update()
	})
}

// ── Delete ──────────────────────────────────────────────────────────────────

// startDeleteEnvironment opens the modal confirmation of the selected
// Environment's removal: the name is typed there, as it is on every page (ADR
// 0027). The window names the rule — an Environment that holds Devices is not
// deleted — and how many pairs it holds.
func (p *Project) startDeleteEnvironment(ctx app.Context) {
	environment, ok := p.findEnvironment(p.selectedEnvironmentID)
	if p.creatingEnvironment || !ok {
		return
	}
	p.deletingEnvironmentID = environment.ID
	p.confirm = uiutil.Confirm{
		Open:      true,
		Danger:    true,
		Label:     "Delete",
		Title:     `Delete the environment "` + environment.Name + `"?`,
		Message:   p.environmentDeleteExplanation(),
		Name:      environment.Name,
		OnInput:   func(_ app.Context, value string) { p.confirm.Value = value },
		OnConfirm: p.commitDeleteEnvironment,
		OnCancel:  p.cancelDeleteEnvironment,
	}
	ctx.Update()
}

// cancelDeleteEnvironment closes the confirmation without a request.
func (p *Project) cancelDeleteEnvironment(ctx app.Context) {
	p.deletingEnvironmentID = uuid.Nil
	p.confirm = uiutil.Confirm{}
	ctx.Update()
}

// commitDeleteEnvironment removes the Environment once its name is typed: the
// server is asked only then, and a name that does not match keeps the
// confirmation open.
func (p *Project) commitDeleteEnvironment(ctx app.Context) {
	if p.deletingEnvironmentID == uuid.Nil {
		return
	}
	environment, ok := p.findEnvironment(p.deletingEnvironmentID)
	if !ok {
		p.cancelDeleteEnvironment(ctx)
		return
	}
	if strings.TrimSpace(p.confirm.Value) != environment.Name {
		p.confirm.Error = "The name does not match"
		ctx.Update()
		return
	}
	p.deleteEnvironment(ctx, environment.ID)
}

// environmentDeleteExplanation is what the danger block and the confirmation
// say about the pairs: how many the Environment holds, once its pair list has
// answered, and the rule the server refuses by (task 66_3).
func (p *Project) environmentDeleteExplanation() string {
	rule := "An Environment that holds Devices is not deleted: remove its pairs first."
	if !p.environmentDevicesLoaded {
		return rule
	}
	return "This Environment holds " + strconv.Itoa(len(p.environmentDevices)) + " " +
		plurals(len(p.environmentDevices), "device", "devices") + ". " + rule
}

// deleteEnvironment sends the deletion at the Draft's Version. After it the
// selection is reset and the list reread; a refused deletion keeps the window
// open with the server's message.
func (p *Project) deleteEnvironment(ctx app.Context, environmentID uuid.UUID) {
	mark := p.markDraft()
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.EnvironmentResponse, error) {
		return content.DeleteEnvironment(c, environmentID, p.draftVersion())
	}, func(ctx app.Context, deleted apiv0.EnvironmentResponse) {
		p.observeDraftVersion(mark, deleted.Version)
		p.deletingEnvironmentID = uuid.Nil
		p.confirm = uiutil.Confirm{}
		if p.selectedEnvironmentID == environmentID {
			p.selectedEnvironmentID = uuid.Nil
			p.environmentsScreen = environmentsList
			p.environmentEdit = environmentEditFields{}
			p.environmentDevices, p.environmentDevicesLoaded = nil, false
			p.pairEditDeviceID, p.pairParamsText, p.pairParamsError = uuid.Nil, "", ""
			p.addingEnvironmentDevice, p.newEnvironmentDeviceID = false, uuid.Nil
		}
		p.loadEnvironments(ctx)
		p.loadDraftState(ctx)
	}, func(ctx app.Context, err error) {
		// An Environment still holding Devices keeps the window open, with the
		// server's message in it; a draft_conflict follows the general rule —
		// the content and the stack reread, the text kept —, the window open too.
		if isDraftConflict(err) {
			p.rejectedDraftWrite(ctx, err, p.loadEnvironments)
			return
		}
		p.confirm.Error = uiutil.ProblemText(err)
		ctx.Update()
	})
}

// plurals returns the plural of a word when n is not one.
func plurals(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
