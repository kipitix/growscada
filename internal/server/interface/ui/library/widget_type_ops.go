package library

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

const defaultHTML = `<div class="widget"></div>`
const defaultScript = "function update() {\n}"

// ── Widget type CRUD ──────────────────────────────────────────────────────────

func (l *Library) createItem(ctx app.Context) {
	ctx = l.compoCtx
	draft := l.draft()
	if draft == nil {
		return
	}
	req := apiv0.CreateWidgetTypeRequest{
		Name:           "New Widget Type",
		HtmlTemplate:   defaultHTML,
		Script:         defaultScript,
		ScriptLanguage: "javascript",
		DefaultWidth:   120,
		DefaultHeight:  60,
		InputPorts:     []apiv0.InputPort{},
	}
	mark := l.markDraft()
	uiutil.Call(ctx, func(c context.Context) (apiv0.CreateWidgetTypeResponse, error) {
		return draft.CreateWidgetType(c, req)
	}, func(ctx app.Context, created apiv0.CreateWidgetTypeResponse) {
		// The new type is the request as the server stored it: listed and
		// editable at once, before the list is reread. Its ID is known to
		// exist from now, so a list requested before it keeps it and its
		// selection (task 61).
		l.observeDraftVersion(mark, created.Version)
		l.draftVersions.Touch(created.ID)
		l.widgetTypes = append(l.widgetTypes, apiv0.WidgetTypeResponse{
			ID:             created.ID,
			LibraryID:      draft.ID(),
			Name:           req.Name,
			HtmlTemplate:   req.HtmlTemplate,
			Script:         req.Script,
			ScriptLanguage: req.ScriptLanguage,
			DefaultWidth:   req.DefaultWidth,
			DefaultHeight:  req.DefaultHeight,
			InputPorts:     req.InputPorts,
			Version:        created.Version,
		})
		l.selectItem(created.ID)
		l.loadList(ctx)
		l.loadDraftState(ctx)
		// The new type opens at once on its details with its name field in
		// editing, so the person names it where the type is shown (task 93,
		// task 95).
		l.detailsScreen = true
		l.screen = screenDetails
		l.startEditing(created.ID, req.Name)
		uiutil.StoreID(ctx, selectedIDKey, created.ID)
		l.onScreen()
		ctx.Update()
	}, l.rejectedDraftWrite)
}

// deleteItem removes the selected WidgetType. The confirmation that names the
// type lives on its details (task 95); the request is the one task 61 had.
func (l *Library) deleteItem(ctx app.Context) {
	ctx = l.compoCtx
	draft := l.draft()
	if l.selectedID == uuid.Nil || draft == nil || l.savingField {
		return
	}
	deletedID := l.selectedID
	l.savingField = true
	uiutil.Call(ctx, func(c context.Context) (apiv0.WidgetTypeResponse, error) {
		return draft.DeleteWidgetType(c, deletedID, l.draftVersion())
	}, func(ctx app.Context, _ apiv0.WidgetTypeResponse) {
		l.savingField = false
		if l.selectedID == deletedID {
			l.clearSelection()
			if l.detailsScreen {
				l.detailsScreen = false
				l.onScreen()
			}
		}
		l.loadList(ctx)
		l.loadDraftState(ctx)
	}, func(ctx app.Context, err error) {
		l.savingField = false
		l.rejectedDraftWrite(ctx, err)
	})
}

func (l *Library) applyChanges(ctx app.Context) {
	if l.selectedID == uuid.Nil {
		return
	}
	current, ok := l.findItem(l.selectedID)
	if !ok {
		return
	}
	l.updateWidgetType(l.selectedID, apiv0.UpdateWidgetTypeRequest{
		Name:           l.edit.name,
		HtmlTemplate:   l.edit.html,
		Script:         l.edit.script,
		ScriptLanguage: l.edit.scriptLang,
		DefaultWidth:   current.DefaultWidth,
		DefaultHeight:  current.DefaultHeight,
		InputPorts:     portsRequest(l.edit.ports),
		Version:        l.draftVersion(),
	})
}

// portsRequest returns a copy of ports, never nil: the body is marshalled later,
// on the Async goroutine, while the editor may already change its ports.
func portsRequest(ports []apiv0.InputPort) []apiv0.InputPort {
	return append([]apiv0.InputPort{}, ports...)
}

// updateWidgetType saves the WidgetType, then records its new version and
// reloads the list. A conflict is the mode's own refusal, reread and shown by
// rejectedDraftWrite.
func (l *Library) updateWidgetType(id uuid.UUID, req apiv0.UpdateWidgetTypeRequest) {
	l.writeType(id, req, nil, nil)
}

// writeType sends the definition req of the WidgetType id: its answer raises
// the Draft's known Version and rereads the list and the Draft's state, and
// onOK runs with it. A refusal goes to onErr; nil hands it to
// rejectedDraftWrite, which shows the server's problem and rereads the Draft.
func (l *Library) writeType(id uuid.UUID, req apiv0.UpdateWidgetTypeRequest, onOK func(app.Context), onErr func(app.Context, error)) {
	draft := l.draft()
	if draft == nil {
		return
	}
	mark := l.markDraft()
	uiutil.Call(l.compoCtx, func(c context.Context) (apiv0.UpdateWidgetTypeResponse, error) {
		return draft.UpdateWidgetType(c, id, req)
	}, func(ctx app.Context, updated apiv0.UpdateWidgetTypeResponse) {
		l.observeDraftVersion(mark, updated.Version)
		l.loadList(ctx)
		l.loadDraftState(ctx)
		if onOK != nil {
			onOK(ctx)
		}
	}, func(ctx app.Context, err error) {
		if onErr != nil {
			onErr(ctx, err)
			return
		}
		l.rejectedDraftWrite(ctx, err)
	})
}

// rejectedDraftWrite shows a refused write and, on a conflict, rereads what
// the Draft's Version and its history decide: the WidgetTypes, the stack, the
// saved states and the libraries' states (task 72_7; ADR 0016/0017).
func (l *Library) rejectedDraftWrite(ctx app.Context, err error) {
	uiutil.ShowError(ctx, err)
	if errors.Is(err, apiclient.ErrConflict) {
		l.rereadAfterConflict(ctx)
	}
	ctx.Update()
}

// rereadAfterConflict rereads what a refused write may have left behind: the
// known Version is forgotten, since the server may have gone back, and the
// WidgetTypes, the stack, the saved states and the libraries' states follow
// (ADR 0016, ADR 0017).
func (l *Library) rereadAfterConflict(ctx app.Context) {
	l.forgetDraftVersion()
	l.loadList(ctx)
	l.loadDraftState(ctx)
	l.loadDraftChanges(ctx)
	l.loadSavedStates(ctx)
	l.loadLibraries(ctx)
}
