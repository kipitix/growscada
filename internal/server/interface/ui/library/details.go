package library

import (
	"errors"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/toast"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// ── The type's details and its screens (task 95) ─────────────────────────────
//
// The details are the hub of one WidgetType: its name, its description, its
// script language, its default size, its preview and the four buttons that
// open the screens of its definition (task 96, task 97). Every field is a unit
// of editing: a blur applies it with one write of the Draft, and an unchanged
// field sends nothing. Delete is here and nowhere else.

// typeScreen is the screen of the open type shown: the details hub, or one of
// the four screens above it. The screens add no step to the navigation chain;
// the panel's arrow goes from one to the details.
type typeScreen string

const (
	screenDetails    typeScreen = "details"
	screenHTML       typeScreen = "html"
	screenScript     typeScreen = "script"
	screenInputPorts typeScreen = "ports"
	screenInputData  typeScreen = "input_data"
)

// screenName is the name of a screen of the type in the navigation line and on
// its tab (task 101): the details are the type's own level, named as well, so
// the chain reads the same on every screen.
func screenName(screen typeScreen) string {
	switch screen {
	case screenDetails:
		return "Details"
	case screenHTML:
		return "HTML Template"
	case screenScript:
		return "Script"
	case screenInputPorts:
		return "Input Ports"
	case screenInputData:
		return "Input Data"
	}
	return ""
}

// previewState is the live preview panel's own state: its width on a desktop
// screen, whether a phone shows its strip collapsed, and the drag of the
// border between the workspace and the panel.
type previewState struct {
	width            int
	collapsed        bool
	resizing         bool
	resizeStartX     float64
	resizeStartWidth int
}

// ── Screens ──────────────────────────────────────────────────────────────────

// enterScreen opens the screen of the type shown, dropping the drafts of the
// screen left. The screen is a level of the navigation line above the type
// (task 101).
func (l *Library) enterScreen(ctx app.Context, screen typeScreen) {
	if !l.typeShown() || l.screen == screen {
		return
	}
	l.resetTypeEdits()
	l.screen = screen
	l.onScreen()
	if l.mounted {
		ctx.Update()
	}
}

// openTypeScreen is the press of a tab (task 101): the saved states close if
// they cover the editor, and the screen opens with the list and the preview
// still beside it.
func (l *Library) openTypeScreen(ctx app.Context, screen typeScreen) {
	if !l.typeShown() {
		return
	}
	if l.historyScreen {
		l.closeHistory()
	}
	l.enterScreen(ctx, screen)
}

// closeScreen returns from a screen to the details: the panel's arrow when it
// goes one level up from a screen.
func (l *Library) closeScreen() {
	if l.screen == screenDetails {
		return
	}
	l.screen = screenDetails
	l.resetTypeEdits()
	l.onScreen()
	if l.mounted {
		l.compoCtx.Update()
	}
}

// resetTypeEdits drops the drafts of the type shown: an open field, its
// refusal and the refusals of the screens. They belong to the screen and the
// type they were opened on, never to the one shown next (task 82, task 95, task
// 97).
func (l *Library) resetTypeEdits() {
	l.editingID, l.editingName, l.nameError = uuid.Nil, "", ""
	l.descEditing, l.descValue, l.descError = false, "", ""
	l.sizeError = ""
	l.htmlError, l.scriptError, l.portsError = "", "", ""
	l.editingCode = ""
}

// ── The name ─────────────────────────────────────────────────────────────────

// startEditing opens the name field with the name as it is now (task 95).
func (l *Library) startEditing(id uuid.UUID, currentName string) {
	l.editingID, l.editingName, l.nameError = id, currentName, ""
	l.descEditing, l.descValue, l.descError = false, "", ""
}

// commitEdit writes the name field: Enter or a blur. An unchanged name is no
// request at all. The server is the only validator; a refusal keeps the field
// open with the typed name and its message under it, and a conflict rereads
// the type and the stack so the next blur states its Version (task 95).
func (l *Library) commitEdit(ctx app.Context) {
	if l.editingID == uuid.Nil || l.savingField {
		return
	}
	it, ok := l.findItem(l.editingID)
	if !ok {
		l.cancelEditing(ctx)
		return
	}
	name := strings.TrimSpace(l.editingName)
	if name == it.Name {
		l.cancelEditing(ctx)
		return
	}
	if name == "" {
		l.nameError = "A name is required"
		ctx.Update()
		return
	}
	req := definitionRequest(it, l.draftVersion())
	req.Name = name
	l.writeDetail(it.ID, req, func(ctx app.Context) {
		l.editingID, l.editingName, l.nameError = uuid.Nil, "", ""
		if l.edit.name == it.Name {
			l.edit.name = name
		}
		ctx.Update()
	}, func(ctx app.Context, text string) {
		l.nameError = text
		ctx.Update()
	})
}

// cancelEditing drops the name edit and the text typed into it.
func (l *Library) cancelEditing(ctx app.Context) {
	l.editingID, l.editingName, l.nameError = uuid.Nil, "", ""
	ctx.Update()
}

// ── The description ──────────────────────────────────────────────────────────

// startDescriptionEdit opens the description with the text the server has.
func (l *Library) startDescriptionEdit(ctx app.Context) {
	it, ok := l.findItem(l.selectedID)
	if !ok || l.savingField {
		return
	}
	l.editingID, l.editingName, l.nameError = uuid.Nil, "", ""
	l.descEditing, l.descValue, l.descError = true, it.Description, ""
	ctx.Update()
}

// cancelDescriptionEdit drops the description edit and the text typed into it.
func (l *Library) cancelDescriptionEdit(ctx app.Context) {
	l.descEditing, l.descValue, l.descError = false, "", ""
	ctx.Update()
}

// commitDescription writes the description: leaving the field or Ctrl/Cmd+
// Enter. An unchanged description sends nothing; a refusal keeps the field open
// with its text and the server's message under it (task 95).
func (l *Library) commitDescription(ctx app.Context) {
	if !l.descEditing || l.savingField {
		return
	}
	it, ok := l.findItem(l.selectedID)
	if !ok {
		l.cancelDescriptionEdit(ctx)
		return
	}
	description := strings.TrimSpace(l.descValue)
	if description == it.Description {
		l.cancelDescriptionEdit(ctx)
		return
	}
	req := definitionRequest(it, l.draftVersion())
	req.Description = &description
	l.writeDetail(it.ID, req, func(ctx app.Context) {
		l.descEditing, l.descValue, l.descError = false, "", ""
		ctx.Update()
	}, func(ctx app.Context, text string) {
		l.descError = text
		ctx.Update()
	})
}

// ── The default size ─────────────────────────────────────────────────────────

// commitSize writes the two size numbers: the blur of either field applies
// both, as one unit of editing (task 95). The server is the validator: a
// refusal keeps the numbers typed and shows its message under the row.
func (l *Library) commitSize(ctx app.Context) {
	if l.savingField {
		return
	}
	it, ok := l.findItem(l.selectedID)
	if !ok {
		return
	}
	width, widthErr := strconv.Atoi(strings.TrimSpace(l.sizeWidth))
	height, heightErr := strconv.Atoi(strings.TrimSpace(l.sizeHeight))
	if widthErr != nil || heightErr != nil {
		l.sizeError = "The size is two whole numbers"
		ctx.Update()
		return
	}
	if width == it.DefaultWidth && height == it.DefaultHeight {
		l.sizeError = ""
		ctx.Update()
		return
	}
	req := definitionRequest(it, l.draftVersion())
	req.DefaultWidth, req.DefaultHeight = width, height
	l.writeDetail(it.ID, req, func(ctx app.Context) {
		l.sizeError = ""
		ctx.Update()
	}, func(ctx app.Context, text string) {
		l.sizeError = text
		ctx.Update()
	})
}

// revertSize puts the two size fields back to the server's numbers, which Esc
// asks for (task 96). The DOM values are set here too: the draft and what the
// browser shows may agree again, and go-app would leave the typed number in
// the field.
func (l *Library) revertSize(ctx app.Context) {
	it, ok := l.findItem(l.selectedID)
	if !ok {
		return
	}
	l.sizeWidth, l.sizeHeight = itoa(it.DefaultWidth), itoa(it.DefaultHeight)
	l.sizeError = ""
	setDOMValue("type-size-width", l.sizeWidth)
	setDOMValue("type-size-height", l.sizeHeight)
	ctx.Update()
}

// ── Delete ───────────────────────────────────────────────────────────────────

// startDelete opens the modal confirmation of the open type: its name is typed
// exactly, so a slip removes nothing (task 82, task 95, task 101).
func (l *Library) startDelete(ctx app.Context) {
	it, ok := l.findItem(l.selectedID)
	if !ok || l.savingField {
		return
	}
	l.editingID, l.editingName, l.nameError = uuid.Nil, "", ""
	l.descEditing, l.descValue, l.descError = false, "", ""
	l.deletingTypeID = it.ID
	l.confirm = uiutil.Confirm{
		Open:      true,
		Danger:    true,
		Label:     "Delete",
		Title:     `Delete the Widget type "` + it.Name + `"?`,
		Name:      it.Name,
		OnInput:   func(_ app.Context, value string) { l.confirm.Value = value },
		OnConfirm: l.commitDelete,
		OnCancel:  l.cancelDelete,
	}
	ctx.Update()
}

// cancelDelete closes the confirmation without a request.
func (l *Library) cancelDelete(ctx app.Context) {
	l.deletingTypeID = uuid.Nil
	l.confirm = uiutil.Confirm{}
	ctx.Update()
}

// commitDelete removes the type once its name is typed: the server is asked
// only then. A name that does not match keeps the confirmation open with the
// text (task 95).
func (l *Library) commitDelete(ctx app.Context) {
	if !l.confirm.Open || l.savingField {
		return
	}
	it, ok := l.findItem(l.deletingTypeID)
	if !ok {
		l.cancelDelete(ctx)
		return
	}
	if strings.TrimSpace(l.confirm.Value) != it.Name {
		l.confirm.Error = "The name does not match"
		ctx.Update()
		return
	}
	l.deletingTypeID = uuid.Nil
	l.confirm = uiutil.Confirm{}
	l.deleteItem(ctx)
}

// ── Writes of the details fields ─────────────────────────────────────────────

// definitionRequest is the whole definition of it as the server last answered
// it, under version: a write of a details field changes one part of it and
// keeps the rest, so one field never sends another tab's stale definition, and
// the Description stays absent unless it is the field being written (a nil one
// keeps the current description).
func definitionRequest(it apiv0.WidgetTypeResponse, version int) apiv0.UpdateWidgetTypeRequest {
	return apiv0.UpdateWidgetTypeRequest{
		Name:           it.Name,
		HtmlTemplate:   it.HtmlTemplate,
		Script:         it.Script,
		ScriptLanguage: it.ScriptLanguage,
		DefaultWidth:   it.DefaultWidth,
		DefaultHeight:  it.DefaultHeight,
		InputPorts:     portsRequest(it.InputPorts),
		Version:        version,
	}
}

// writeDetail writes the definition the details fields edit: one request, one
// Version, one DraftChange (ADR 0008, ADR 0016). A refusal keeps the field
// open with its text — a 400 shows the server's message under it and rereads
// nothing, a 409 rereads the type and the stack and says the data is refreshed,
// so the next blur sends the text again (task 95).
//
// The answer belongs to the type it was sent for: the person may open another
// type while the write is in flight (the way back stays open), and the ports
// onOK restores or a refusal shows belong to no editor then. A conflict is the
// Draft's own and is handled wherever the person is; a refusal of a type left
// is a toast, since its field is gone (task 97).
func (l *Library) writeDetail(id uuid.UUID, req apiv0.UpdateWidgetTypeRequest, onOK func(app.Context), showError func(app.Context, string)) {
	if l.savingField || l.draft() == nil {
		return
	}
	l.savingField = true
	l.writeType(id, req, func(ctx app.Context) {
		l.savingField = false
		if l.selectedID != id {
			return // the type left: its answer is no editor's
		}
		if onOK != nil {
			onOK(ctx)
		}
	}, func(ctx app.Context, err error) {
		l.savingField = false
		if errors.Is(err, apiclient.ErrConflict) {
			l.rereadAfterConflict(ctx)
			l.showOutOfDate(ctx, err)
			ctx.Update()
			return
		}
		if l.selectedID != id {
			uiutil.ShowError(ctx, err)
			return
		}
		showError(ctx, uiutil.ProblemText(err))
	})
}

// showOutOfDate is the toast of a refused field write: the type and the stack
// on screen are the server's again, and what was typed stays in its field
// (task 95).
func (l *Library) showOutOfDate(ctx app.Context, err error) {
	problem := toast.FromError(err)
	problem.Problem.Title = "Changes are out of date, the data is refreshed"
	ctx.NewActionWithValue(toast.ActionAdd, problem)
}
