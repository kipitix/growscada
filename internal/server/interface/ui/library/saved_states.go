package library

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/savedstates"
	"github.com/kipitix/growscada/internal/server/interface/ui/toast"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// The Library mode's Save and its history (task 72_2; ADR 0021): Save fixes
// the selected library's Draft as a saved state, the history lists them and
// their titles are renamed. The Draft is still written at once, so the
// indicator is the Draft's own unsaved-changes flag, its Version against its
// Clean Version (ADR 0016, amendments 2026-11-10 and 2026-11-16; task 74).

// loadSavedStates (re)loads the history of the selected library's Draft. A 404
// means the library is gone and leaves it (libraryGone).
func (l *Library) loadSavedStates(ctx app.Context) {
	if l.libraryID == uuid.Nil {
		l.savedStates, l.savedStatesLoaded = nil, false
		return
	}
	uiutil.LoadForGone(l.compoCtx, &l.savedStatesReloader, l.draft,
		func(c context.Context, lib *apiclient.LibraryClient) ([]apiv0.SavedStateResponse, error) {
			return lib.SavedStates(c)
		},
		func(ctx app.Context, _ *apiclient.LibraryClient, savedStates []apiv0.SavedStateResponse) {
			l.savedStates, l.savedStatesLoaded = savedStates, true
		}, l.libraryGone, l.loadSavedStates)
}

// hasUnsavedChanges reports whether the Draft moved since its content last
// equalled a saved state's. The flag is the server's — the Draft's own Clean
// Version marker (ADR 0016, amendments 2026-11-10 and 2026-11-16; task 74) —,
// so a Discard, a Load, a Revert and a Save all follow it without this tab
// remembering anything.
func (l *Library) hasUnsavedChanges() bool {
	return l.draftUnsaved
}

// saveFromShortcut is Ctrl+S: the history screen with its Save form when the
// Draft has unsaved changes, nothing otherwise (task 72_7; task 91; ADR 0021).
func (l *Library) saveFromShortcut(ctx app.Context) {
	if !l.hasUnsavedChanges() || l.savingSavedState {
		return
	}
	l.openHistory()
}

// saveSavedState confirms the Save form: the Draft as it is becomes a saved
// state with the title the form holds. The author is the stored user name,
// which the User name page sets and OnMount's Watch follows (task 90; task 91).
func (l *Library) saveSavedState(title string) {
	draft := l.draft()
	if draft == nil || l.savingSavedState || l.loadingSavedState != 0 {
		return
	}
	title, author := strings.TrimSpace(title), strings.TrimSpace(l.saveAuthor)
	if title == "" || author == "" {
		uiutil.ShowError(l.compoCtx, fmt.Errorf("a title and an author are required"))
		return
	}
	l.savingSavedState = true
	l.compoCtx.LocalStorage().Set(uiutil.AuthorKey, author)
	version := l.draftVersion()
	uiutil.Call(l.compoCtx, func(c context.Context) (apiv0.SavedStateResponse, error) {
		return draft.SaveSavedState(c, apiv0.CreateSavedStateRequest{Version: version, Title: title, Author: author})
	}, func(ctx app.Context, saved apiv0.SavedStateResponse) {
		if draft != l.draft() {
			l.savingSavedState = false
			return
		}
		l.savingSavedState = false
		l.history.StartNew("Save " + uiutil.FormatTime(time.Now()))
		ctx.NewActionWithValue(toast.ActionAdd, toast.Problem{Problem: apiv0.Problem{
			Title:  fmt.Sprintf("Saved state %d saved", saved.Number),
			Detail: saved.Title,
		}})
		l.loadSavedStates(ctx)
		l.loadDraftState(ctx) // the Save made the Draft its saved state's content
		l.loadLibraries(ctx)  // the status follows the new last saved state
		ctx.Update()
	}, func(ctx app.Context, err error) {
		if draft != l.draft() {
			l.savingSavedState = false
			return
		}
		l.savingSavedState = false
		uiutil.ShowError(ctx, err)
		if errors.Is(err, apiclient.ErrConflict) {
			l.forgetDraftVersion()
			l.loadDraftState(ctx)
			l.loadDraftChanges(ctx)
			l.loadList(ctx)
		}
		l.loadSavedStates(ctx)
		l.loadLibraries(ctx)
		ctx.Update()
	})
}

// openHistory shows the saved states of the selected library, read afresh
// (task 84): a screen of its own, in place of the list or the type shown. The
// form at its top starts on a fresh name, so the Save button and Ctrl+S land
// ready to fix a new saved state; the screen owns that name and the mode keeps
// none, so a name typed for one library never reaches another (task 91).
func (l *Library) openHistory() {
	if l.libraryID == uuid.Nil {
		return
	}
	l.historyScreen = true
	l.history.StartNew("Save " + uiutil.FormatTime(time.Now()))
	l.loadSavedStates(l.compoCtx)
	l.loadHistoryLabels(l.compoCtx)
	l.onScreen()
	l.compoCtx.Update()
}

// toggleHistory opens the saved states or, when they are shown, closes them and
// returns to the editor: the panel's one button is both ways (task 91).
func (l *Library) toggleHistory() {
	if l.historyScreen {
		l.closeHistory()
		return
	}
	l.openHistory()
}

// Trail names the levels above the library in the navigation line (task 93,
// task 101): the list the mode's editor shows and, over it, the type with the
// screen shown — Details included, so every screen names its place — and the
// saved states when they cover the editor. Every level above the last goes up
// to that level; the last is the place shown.
func (l *Library) Trail() []string {
	if l.libraryID == uuid.Nil {
		return nil
	}
	levels := []string{contentName}
	if it, ok := l.findItem(l.selectedID); ok {
		levels = append(levels, it.Name, screenName(l.screen))
	}
	if l.historyScreen {
		levels = append(levels, "Saved states")
	}
	return levels
}

// CloseTrailTo closes the screens above level and leaves that level shown
// (task 93): what the steps of the navigation line and the panel's arrow do
// when they go more than one level up. Level 0 is the list itself.
func (l *Library) CloseTrailTo(level int) {
	levels := l.Trail()
	if len(levels) == 0 {
		return
	}
	if level < 0 || level >= len(levels)-1 {
		// The last level is the place shown: nothing above it to close.
		return
	}
	if l.historyScreen {
		l.closeHistory()
	}
	switch {
	case level == 0:
		// The list closes the type and the screen above it.
		l.closeType()
	case level == 1:
		// The type leaves its details; the screen is a level of its own, so
		// closing to it only drops the saved states above it.
		l.closeScreen()
	}
}

// closeHistory returns from the saved states to the editor, dropping the name
// being edited.
func (l *Library) closeHistory() {
	l.historyScreen = false
	if l.history != nil {
		l.history.Reset()
	}
	l.onScreen()
	if l.mounted {
		l.compoCtx.Update()
	}
}

// onScreen tells Root the saved states opened or closed, so the navigation
// line above adds or drops its step (task 91, task 98).
func (l *Library) onScreen() {
	if l.OnScreen != nil {
		l.OnScreen()
	}
}

// renameSavedState saves the name the history screen edited. It states no
// Draft Version: another Engineer's writes do not refuse it (ADR 0021).
func (l *Library) renameSavedState(ctx app.Context, number int, title string) {
	draft := l.draft()
	if draft == nil || number == 0 || title == "" {
		return
	}
	uiutil.Call(l.compoCtx, func(c context.Context) (apiv0.SavedStateResponse, error) {
		return draft.RenameSavedState(c, number, apiv0.RenameSavedStateRequest{Title: title})
	}, func(ctx app.Context, _ apiv0.SavedStateResponse) {
		if draft != l.draft() {
			return
		}
		l.loadSavedStates(ctx)
		ctx.Update()
	}, nil)
}

// renderSaveButton is the panel's list: it opens the saved states of the
// library, where the Draft sits as the newest state and the form names the next
// one, and pressing it again returns to the editor (task 91). It stays enabled
// without changes, since it is also the way to browse them. While the saved
// states are shown it is blue, as the mode's other pages are; a Draft with
// changes unsaved carries a yellow dot instead of a line of text (task 101).
func (l *Library) renderSaveButton() app.UI {
	title := "The saved states of the library"
	kind := ""
	if l.historyScreen {
		title, kind = "Close the saved states", "accent"
	}
	button := uiutil.PanelButtonKind(uiutil.IconSavedStates(), kind, l.libraryID != uuid.Nil,
		title, func(app.Context, app.Event) { l.toggleHistory() },
		app.EventScope("save")).
		Attr("data-history-button", "1")
	if l.hasUnsavedChanges() {
		button = button.Attr("data-saved-state-unsaved", "1")
	}
	return button
}

// renderScreenTabs is the five screens of the type as one row of icon toggles
// (task 101): the one shown is blue, as the selected row is, and a tab works
// while the saved states cover the editor — its press closes them first, and
// none is lit while they cover it, so the saved states and a screen never shine
// together.
func (l *Library) renderScreenTabs() app.UI {
	shown := l.typeShown()
	tabs := []struct {
		screen typeScreen
		icon   app.UI
		title  string
	}{
		{screenDetails, uiutil.IconDetails(), "Details"},
		{screenHTML, uiutil.IconCode(), "HTML Template"},
		{screenScript, uiutil.IconScript(), "Script"},
		{screenInputPorts, uiutil.IconPorts(), "Input Ports"},
		{screenInputData, uiutil.IconInputData(), "Input Data"},
	}
	body := make([]app.UI, 0, len(tabs))
	for _, tab := range tabs {
		tab := tab
		active := shown && !l.historyScreen && l.screen == tab.screen
		kind := ""
		if active {
			kind = "accent"
		}
		body = append(body, uiutil.IconButton(tab.icon, kind, shown,
			tab.title, uiutil.ButtonBar,
			func(ctx app.Context, _ app.Event) { l.openTypeScreen(ctx, tab.screen) },
			app.EventScope("type-tab/"+string(tab.screen))).
			Attr("data-type-tab", string(tab.screen)).
			Attr("aria-pressed", uiutil.BoolAttr(active)))
	}
	return app.Div().
		Attr("data-type-tabs", "1").
		Style("display", "flex").
		Style("flex-wrap", "wrap").
		Style("align-items", "center").
		Style("gap", "4px").
		Body(body...)
}

// renderHistoryScreen is the history of the selected library's saved states
// (task 84): the screen both modes share, fed with this library's history and
// its Save form (task 91).
func (l *Library) renderHistoryScreen() app.UI {
	screen := l.history
	screen.Rows = l.historyRows()
	screen.Loaded = l.savedStatesLoaded
	screen.Loading = l.loadingSavedState != 0
	screen.AllLabels = l.historyLabels
	screen.CanSave = l.hasUnsavedChanges()
	screen.Saving = l.savingSavedState
	screen.Busy = l.loadingSavedState != 0
	screen.Author = l.saveAuthor
	screen.OnSave = func(ctx app.Context, title string) { l.saveSavedState(title) }
	screen.OnLoad = func(ctx app.Context, number int) { l.loadSavedState(number) }
	screen.OnRename = func(ctx app.Context, number int, title string) {
		l.renameSavedState(ctx, number, title)
	}
	screen.OnAssign = func(ctx app.Context, number int, labelID uuid.UUID) {
		l.assignLabel(ctx, number, labelID)
	}
	screen.OnUnassign = func(ctx app.Context, number int, labelID uuid.UUID) {
		l.unassignLabel(ctx, number, labelID)
	}
	screen.OnManageLabels = func(ctx app.Context) { l.manageLabels(ctx) }
	return screen
}

// historyRows maps the history to the screen's rows: each carries the labels
// that mark it (task 84, task 85_3).
func (l *Library) historyRows() []savedstates.Row {
	rows := make([]savedstates.Row, len(l.savedStates))
	for i, saved := range l.savedStates {
		rows[i] = savedstates.Row{
			Number:  saved.Number,
			Title:   saved.Title,
			Author:  saved.Author,
			SavedAt: saved.CreatedAt,
			Labels:  saved.Labels,
		}
	}
	return rows
}
