package library

import (
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// ── The fields of the type's screens (task 97) ───────────────────────────────
//
// A field is one unit of editing: its blur — or Enter, or the tick beside it —
// writes the whole definition of the type with that field changed, and a field
// left as the server has it writes nothing. One write is one request, one
// Version and one DraftChange (ADR 0008, ADR 0016, ADR 0017). The server is the
// only validator: a 400 keeps the text with the message under the field and
// rereads nothing, a 409 rereads the type and the stack, keeps the text and
// raises the known Version, so the next blur sends it again (writeDetail). The
// cross, and Esc, puts the server's value back.

// screenFieldError is the refusal shown under a screen's field.
func (l *Library) screenFieldError(screen typeScreen) string {
	switch screen {
	case screenHTML:
		return l.htmlError
	case screenScript:
		return l.scriptError
	case screenInputPorts:
		return l.portsError
	}
	return ""
}

// setScreenFieldError keeps the refusal of a screen's field, or clears it.
func (l *Library) setScreenFieldError(screen typeScreen, text string) {
	switch screen {
	case screenHTML:
		l.htmlError = text
	case screenScript:
		l.scriptError = text
	case screenInputPorts:
		l.portsError = text
	}
}

// startCodeEdit opens the editor of the code of screen: its pencil or a click
// on the code itself, as the name and the description open (task 101).
func (l *Library) startCodeEdit(ctx app.Context, screen typeScreen) {
	if l.savingField || !l.typeShown() || l.editingCode == screen {
		return
	}
	l.editingCode = screen
	l.setScreenFieldError(screen, "")
	ctx.Update()
}

// commitCodeField writes the code editor of screen — the HTML template or the
// script — when its text left the server's one, and puts the screen back to
// reading the code the server keeps. A refused write keeps the editor open with
// the text typed.
func (l *Library) commitCodeField(ctx app.Context, screen typeScreen) {
	it, ok := l.findItem(l.selectedID)
	if !ok || l.savingField {
		return
	}
	req := definitionRequest(it, l.draftVersion())
	switch screen {
	case screenHTML:
		if l.edit.html == it.HtmlTemplate {
			l.editingCode = ""
			l.setScreenFieldError(screen, "")
			ctx.Update()
			return
		}
		req.HtmlTemplate = l.edit.html
	case screenScript:
		if l.edit.script == it.Script {
			l.editingCode = ""
			l.setScreenFieldError(screen, "")
			ctx.Update()
			return
		}
		req.Script = l.edit.script
	default:
		return
	}
	l.writeScreen(it.ID, req, screen, func() { l.editingCode = "" }, nil)
}

// revertCodeField puts the server's text back into the code editor of screen:
// the cross and Esc ask for it.
func (l *Library) revertCodeField(ctx app.Context, screen typeScreen) {
	it, ok := l.findItem(l.selectedID)
	if !ok {
		return
	}
	switch screen {
	case screenHTML:
		l.edit.html = it.HtmlTemplate
	case screenScript:
		l.edit.script = it.Script
	default:
		return
	}
	l.editingCode = ""
	l.setScreenFieldError(screen, "")
	ctx.Update()
}

// commitPorts writes the ports of the open type as the screen edits them: one
// field of one port changed in place, or a port added or removed.
func (l *Library) commitPorts(ctx app.Context) {
	it, ok := l.findItem(l.selectedID)
	if !ok || l.savingField {
		return
	}
	if slices.Equal(l.edit.ports, it.InputPorts) {
		l.setScreenFieldError(screenInputPorts, "")
		ctx.Update()
		return
	}
	req := definitionRequest(it, l.draftVersion())
	req.InputPorts = portsRequest(l.edit.ports)
	l.writeScreen(it.ID, req, screenInputPorts, nil, nil)
}

// revertPorts puts the server's ports back, dropping the typing of the add form
// and any edit of a port in place.
func (l *Library) revertPorts(ctx app.Context) {
	it, ok := l.findItem(l.selectedID)
	if !ok {
		return
	}
	l.edit.ports = portsRequest(it.InputPorts)
	l.clearPortForm()
	l.setScreenFieldError(screenInputPorts, "")
	ctx.Update()
}

// startAddPort opens the row a new port is typed into: the "+" of the screen
// (task 101). The row's tick adds the port, its cross drops the row.
func (l *Library) startAddPort(ctx app.Context) {
	if l.savingField || !l.typeShown() {
		return
	}
	l.clearPortForm()
	l.addingPort = true
	ctx.Update()
}

// cancelAddPort drops the row a new port was typed into without a request.
func (l *Library) cancelAddPort(ctx app.Context) {
	l.clearPortForm()
	l.setScreenFieldError(screenInputPorts, "")
	ctx.Update()
}

// startRemovePort opens the modal confirmation of the port at index: a yes or
// no, a port being one row of the screen (task 101).
func (l *Library) startRemovePort(ctx app.Context, index int) {
	if l.savingField || index < 0 || index >= len(l.edit.ports) {
		return
	}
	p := l.edit.ports[index]
	l.deletingPort = index
	l.confirm = uiutil.Confirm{
		Open:      true,
		Danger:    true,
		Label:     "Delete",
		Title:     `Remove the input port "` + p.Name + `"?`,
		OnConfirm: l.commitRemovePort,
		OnCancel:  l.cancelRemovePort,
	}
	ctx.Update()
}

// cancelRemovePort closes the confirmation without a request.
func (l *Library) cancelRemovePort(ctx app.Context) {
	l.deletingPort = -1
	l.confirm = uiutil.Confirm{}
	ctx.Update()
}

// commitRemovePort removes the port once Delete is pressed: the confirmation
// asks no name, a port being one row of the screen.
func (l *Library) commitRemovePort(ctx app.Context) {
	if l.deletingPort < 0 || l.deletingPort >= len(l.edit.ports) {
		l.cancelRemovePort(ctx)
		return
	}
	index := l.deletingPort
	l.deletingPort = -1
	l.confirm = uiutil.Confirm{}
	l.removePort(ctx, index)
}

// addPort appends the port the add form names and writes the list at once: a
// value checked here (an empty name, an identifier, a duplicate) sends nothing,
// and a refusal of the server puts the list back and keeps the refusal under
// the form (task 96, task 97).
func (l *Library) addPort(ctx app.Context) {
	it, ok := l.findItem(l.selectedID)
	if !ok || l.savingField {
		return
	}
	name := strings.TrimSpace(l.newPortName)
	switch {
	case name == "":
		l.setScreenFieldError(screenInputPorts, "A port name is required")
		ctx.Update()
		return
	case !uiutil.IsValidJSIdentifier(name):
		l.setScreenFieldError(screenInputPorts, "A port name is a JavaScript identifier")
		ctx.Update()
		return
	}
	for _, p := range l.edit.ports {
		if p.Name == name {
			l.setScreenFieldError(screenInputPorts, "A port with this name exists")
			ctx.Update()
			return
		}
	}
	previous := portsRequest(l.edit.ports)
	l.edit.ports = append(l.edit.ports, apiv0.InputPort{
		Name:        name,
		Description: l.newPortDesc,
		TypeHint:    l.newPortType,
	})
	// The row the port was typed into closes at once: the port itself is on the
	// list already, and two rows for one port would stand there until the answer
	// (task 101). A refusal opens the row again with its text.
	l.addingPort = false
	req := definitionRequest(it, l.draftVersion())
	req.InputPorts = portsRequest(l.edit.ports)
	l.writeScreen(it.ID, req, screenInputPorts, func() {
		l.clearPortForm()
	}, func() {
		l.edit.ports = previous
		l.addingPort = true
	})
}

// removePort removes the port at index and writes the list at once; a refusal
// puts it back where it was.
func (l *Library) removePort(ctx app.Context, index int) {
	it, ok := l.findItem(l.selectedID)
	if !ok || l.savingField || index < 0 || index >= len(l.edit.ports) {
		return
	}
	previous := portsRequest(l.edit.ports)
	ports := make([]apiv0.InputPort, 0, len(l.edit.ports)-1)
	for i, p := range l.edit.ports {
		if i != index {
			ports = append(ports, p)
		}
	}
	l.edit.ports = ports
	req := definitionRequest(it, l.draftVersion())
	req.InputPorts = portsRequest(l.edit.ports)
	l.writeScreen(it.ID, req, screenInputPorts, nil, func() {
		l.edit.ports = previous
	})
}

// writeScreen sends the definition req with the screen's field changed. onOK
// runs on the answer, onRestore before an error is shown: an added or removed
// port is put back, a field typed in place keeps its text.
func (l *Library) writeScreen(id uuid.UUID, req apiv0.UpdateWidgetTypeRequest, screen typeScreen, onOK, onRestore func()) {
	l.writeDetail(id, req, func(ctx app.Context) {
		l.setScreenFieldError(screen, "")
		l.pruneInputValues()
		if onOK != nil {
			onOK()
		}
		ctx.Update()
	}, func(ctx app.Context, text string) {
		if onRestore != nil {
			onRestore()
		}
		l.setScreenFieldError(screen, text)
		ctx.Update()
	})
}
