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

// commitCodeField writes the code editor of screen — the HTML template or the
// script — when its text left the server's one.
func (l *Library) commitCodeField(ctx app.Context, screen typeScreen) {
	it, ok := l.findItem(l.selectedID)
	if !ok || l.savingField {
		return
	}
	req := definitionRequest(it, l.draftVersion())
	switch screen {
	case screenHTML:
		if l.edit.html == it.HtmlTemplate {
			l.setScreenFieldError(screen, "")
			ctx.Update()
			return
		}
		req.HtmlTemplate = l.edit.html
	case screenScript:
		if l.edit.script == it.Script {
			l.setScreenFieldError(screen, "")
			ctx.Update()
			return
		}
		req.Script = l.edit.script
	default:
		return
	}
	l.writeScreen(it.ID, req, screen, nil, nil)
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
	req := definitionRequest(it, l.draftVersion())
	req.InputPorts = portsRequest(l.edit.ports)
	l.writeScreen(it.ID, req, screenInputPorts, func() {
		l.clearPortForm()
	}, func() {
		l.edit.ports = previous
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
