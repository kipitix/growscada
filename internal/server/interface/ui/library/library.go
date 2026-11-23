package library

import (
	"context"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/draglist"
	"github.com/kipitix/growscada/internal/server/interface/ui/savedstates"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
	"github.com/kipitix/growscada/internal/server/interface/ui/username"
)

// ── Component ─────────────────────────────────────────────────────────────────

type Library struct {
	app.Compo
	// compoCtx is the component's own context, captured in OnMount. Async work
	// dispatches its result through it: an event handler's ctx belongs to the
	// element that fired the event, and go-app silently drops Dispatch once that
	// element is unmounted (e.g. a tab that turns into its rename input), which
	// would lose the result and leave a Reloader loading forever.
	compoCtx  app.Context
	mounted   bool
	ThemeMode string // exported so go-app detects theme changes and re-renders
	client    *apiclient.Client
	// libraries are the server's; libraryID is the one selected, whose Draft
	// (widgetTypes) is shown, uuid.Nil if none.
	libraries         []apiv0.LibraryListResponse
	librariesReloader uiutil.Reloader
	libraryID         uuid.UUID
	// libraryClient is the client of the library libraryID, nil if none: the
	// key of its lists' loads.
	libraryClient *apiclient.LibraryClient
	widgetTypes   []apiv0.WidgetTypeResponse
	// The list and the workspace of the selected WidgetType stand side by side
	// (task 101): the list is the left column of the mode's editor, the details
	// of the type selected — or the screen it opened — the middle one, and the
	// preview the right one. A phone shows one column at a time. The selection
	// is the workspace: a selected row always has its details beside it, and
	// the way back to the list clears it. The order of the list is the person's
	// own, keyed by the library (task 99, ADR 0024): it is a setting, never
	// content, so it states no Draft Version and no ProjectFile carries it.
	typeOrder            draglist.Order
	typeOrderSeq         int
	savingTypeOrder      bool
	typeOrderUnavailable bool
	// releaseTypeTouch ends the pointer-drag listeners the list installed on a
	// phone (task 93).
	releaseTypeTouch func()
	// dragFromType is the row a desktop drag of the list started on, -1 for
	// none; draggingType says one is in flight, so the rows can show where a
	// drop would land (task 93).
	dragFromType int
	draggingType bool
	// history is the screen that lists the saved states, shared with the
	// Project mode (savedstates.Screen).
	history *savedstates.Screen
	// historyLabels are the labels of the Organization, the menu of every
	// saved state of the history; historyLabelsReloader loads them when
	// History opens and on a label event (task 85_3; ADR 0025).
	historyLabels         []apiv0.LabelResponse
	historyLabelsReloader uiutil.Reloader
	// draftVersions holds the Version of the selected library's Draft: every
	// write of its content states it and every content DTO carries it
	// (ADR 0016). One number serves the whole Draft, so it is also what says
	// whether a reread list is newer than the one shown (uiutil.Versions).
	draftVersions uiutil.Versions
	reloader      uiutil.Reloader
	// draftStateReloader loads the Draft's Version when the WidgetTypes carry
	// none: the Draft of a library without one.
	draftStateReloader uiutil.Reloader
	// unsavedReloader loads the Draft's unsaved-changes flag on the events of
	// its content alone, never raising the known Version (task 74).
	unsavedReloader uiutil.Reloader
	// ── saved states (task 72_2; ADR 0021) ─────────────────────────────────
	// savedStates is the history of the selected library's Draft, newest first;
	// savedStatesLoaded is false until its first answer. saveAuthor is the name
	// a Save signs with; savingSavedState marks the request in flight. The name
	// of the saved state being made lives in the history screen alone.
	savedStates         []apiv0.SavedStateResponse
	savedStatesLoaded   bool
	savedStatesReloader uiutil.Reloader
	savingSavedState    bool
	saveAuthor          string
	// historyScreen is true while the saved states are shown in place of the
	// editor (task 84): History opens them and the way back closes them.
	// loadingSavedState is the number of the saved state being loaded into the
	// Draft (0: none).
	historyScreen     bool
	loadingSavedState int
	// contentReplacements counts the replacements of the whole Draft (a load of
	// a saved state): the first list of WidgetTypes requested after one
	// replaces the editor instead of merging it, so a text typed but never
	// applied does not survive the load. appliedReplacements is the last one
	// whose list was applied; every later list is an ordinary one again
	// (task 84).
	contentReplacements uint64
	appliedReplacements uint64
	// draftUnsaved is the unsaved-changes flag of the selected library's
	// Draft, as the server answers it: its Version is above its Clean Version
	// (ADR 0016, amendment 2026-11-10; task 74). The editor draws it and never
	// derives it.
	draftUnsaved bool
	// draftStateLoaded is false until the first answer of the Draft's state:
	// the header says nothing about saved changes before it.
	draftStateLoaded bool
	// ── DraftChange stack (ADR 0017) ───────────────────────────────────────
	// changes is the state of the Draft's undo/redo stack, read on mount, on a
	// resync, after the content events and after each undo or redo;
	// changesLoaded is false until the first answer, so the buttons stay
	// disabled before it. undoing and redoing mark a command in flight.
	changes         apiv0.DraftChangesResponse
	changesLoaded   bool
	changesReloader uiutil.Reloader
	undoing         bool
	redoing         bool
	selectedID      uuid.UUID
	// edit is the editor's state that comes from the server.
	edit editFields
	// ── The type's details and the screens it opens (task 95) ─────────────
	// screen is the screen of the open type: the details hub or one of the
	// four screens above it (task 96). The screens add no step to the
	// navigation chain; the panel's arrow goes from one to the details.
	screen typeScreen
	// nameError is the name field's refusal, shown under it with the typed
	// name kept; the description has its own edit and error, and the size row
	// its numbers and error (task 95).
	nameError   string
	descEditing bool
	descValue   string
	descError   string
	sizeWidth   string
	sizeHeight  string
	sizeError   string
	// htmlError, scriptError and portsError are the refusals of the screens'
	// fields, shown under the field with the typed text kept (task 97).
	htmlError   string
	scriptError string
	portsError  string
	// savingField marks a write of a details field in flight: the fields wait
	// for it, so a blur never states a Version the write about to land makes
	// stale.
	savingField bool
	// editingCode is the code screen whose editor is open ("" for none): the
	// template and the script are read in place until their pencil or the code
	// itself is clicked (task 101).
	editingCode typeScreen
	// deleting is the delete confirmation of the open type: the person types
	// its name, so a slip removes nothing (task 82, task 95).
	// confirm is the modal window of a confirmation (task 101): removing the
	// type or a port, and loading a saved state over unsaved changes.
	confirm uiutil.Confirm
	// deletingTypeID is the WidgetType the open confirmation removes
	// (uuid.Nil: none).
	deletingTypeID uuid.UUID
	// preview is the live preview panel: its width on a desktop screen,
	// whether a phone shows the strip collapsed and the drag of its border
	// (task 95, task 96).
	preview previewState
	// inputValues[portName] is the Input Data value of the open type's preview.
	// The values live in LocalStorage under inputDataKey and never reach the
	// server: they are the person's own test data, in no Draft, saved state,
	// ProjectFile or Deployment (task 96, task 97).
	inputValues map[string]string
	editingID   uuid.UUID
	editingName string
	// add-port form state
	newPortName string
	newPortDesc string
	newPortType string
	// addingPort shows the row a new port is typed into (task 101): the "+" of
	// the screen opens it, its tick adds the port and its cross drops the row.
	addingPort bool
	// deletingPort is the index of the port whose removal is confirmed (-1:
	// none).
	deletingPort int
	// onKeyDown listens for Ctrl+Z and Ctrl+Shift+Z while the mode is shown;
	// it is released with the component (noKeyDown).
	onKeyDown app.Func

	// OnBack is the panel's way back to the selection page (task 84, task 91).
	// Root owns the page and sets it when it builds the mode; a mode nothing
	// wired shows no way back. The library's name is not in the panel: the
	// navigation line above carries it. OnScreen tells Root a screen opened or
	// closed, so its navigation line draws the step (task 91, task 98).
	OnBack   func()
	OnScreen func()
}

// selectedIDKey is the LocalStorage key of the selected WidgetType,
// libraryIDKey that of the selected library.
const (
	selectedIDKey = "library:selectedID"
	libraryIDKey  = "library:selectedLibrary"
)

// previewWidthKey is the LocalStorage key of the preview panel's width and
// previewCollapsedKey that of a phone's collapsed strip (task 95).
const (
	previewWidthKey     = "library:previewWidth"
	previewCollapsedKey = "library:previewCollapsed"
)

// defaultPreviewWidth is the preview panel's width before the person drags its
// border.
const defaultPreviewWidth = 320

func NewLibrary(client *apiclient.Client) *Library {
	return &Library{
		client:       client,
		history:      savedstates.New(),
		dragFromType: -1,
		deletingPort: -1,
		preview:      previewState{width: defaultPreviewWidth},
		screen:       screenDetails,
	}
}

func (l *Library) OnMount(ctx app.Context) {
	l.compoCtx, l.mounted = ctx, true
	ctx.ObserveState("theme", &l.ThemeMode)
	l.selectedID = uiutil.LoadID(ctx, selectedIDKey)
	ctx.LocalStorage().Get(previewWidthKey, &l.preview.width)
	ctx.LocalStorage().Get(previewCollapsedKey, &l.preview.collapsed)
	if l.preview.width < 160 {
		l.preview.width = defaultPreviewWidth
	}
	// Root announces the library the selection page shows (SetLibrary); the
	// key read here is the same one, for the tab that opens it first.
	l.libraryID = uiutil.LoadID(ctx, libraryIDKey)
	l.loadLibraries(ctx)
	l.loadList(ctx)
	l.loadDraftState(ctx)
	l.loadDraftChanges(ctx)
	ctx.LocalStorage().Get(uiutil.AuthorKey, &l.saveAuthor)
	// The User name page writes another name: the next Save signs with it
	// (task 90).
	username.Watch(ctx, &l.saveAuthor)
	l.loadSavedStates(ctx)
	l.listenShortcuts()
	l.handleServerEvents(ctx)
	// The order of the list is the person's own, keyed by the library, and the
	// pointer drag of a phone is installed for the list shown (task 93).
	l.loadTypeOrder(ctx)
	l.installTypeTouch()
}

// OnDismount releases the keyboard shortcuts of the Draft left and the
// pointer drag of the list.
func (l *Library) OnDismount() {
	l.mounted = false
	l.noKeyDown()
	l.uninstallTypeTouch()
}

// ── Input Data ────────────────────────────────────────────────────────────────

// callDraft runs call against the Draft of the library shown, if there is one,
// and hands its answer to onOK only while that Draft is still the one shown: a
// response for the library left is dropped. onErr nil shows the error as a
// toast.
func callDraft[T any](l *Library, call func(context.Context, *apiclient.LibraryClient) (T, error), onOK func(app.Context, T), onErr func(app.Context, error)) {
	draft := l.draft()
	if draft == nil {
		return // no library shown
	}
	uiutil.Call(l.compoCtx, func(c context.Context) (T, error) {
		return call(c, draft)
	}, func(ctx app.Context, v T) {
		if draft == l.draft() && onOK != nil {
			onOK(ctx, v)
		}
	}, func(ctx app.Context, err error) {
		if draft != l.draft() {
			return // the Draft left: its failure is not this one's
		}
		if onErr != nil {
			onErr(ctx, err)
			return
		}
		uiutil.ShowError(ctx, err)
	})
}

// ── Selection helpers ─────────────────────────────────────────────────────────

// clearSelection deselects the widget type and empties its editor.
func (l *Library) clearSelection() {
	l.selectedID = uuid.Nil
	l.edit = editFields{}
	l.sizeWidth, l.sizeHeight = "", ""
	l.screen = screenDetails
	l.inputValues = nil
	l.resetTypeEdits()
	l.clearPortForm()
}

func (l *Library) findItem(id uuid.UUID) (apiv0.WidgetTypeResponse, bool) {
	return uiutil.FindByID(l.shownTypes(), id, uiutil.WidgetTypeID)
}

// ── Library helpers ───────────────────────────────────────────────────────────

// draft returns the client of the selected library, nil if none.
func (l *Library) draft() *apiclient.LibraryClient {
	if l.libraryClient == nil || l.libraryClient.ID() != l.libraryID {
		l.libraryClient = nil
		if l.libraryID != uuid.Nil {
			l.libraryClient = l.client.Library(l.libraryID)
		}
	}
	return l.libraryClient
}

// selectedLibrary returns the selected library as last loaded.
func (l *Library) selectedLibrary() (apiv0.LibraryListResponse, bool) {
	return uiutil.FindByID(l.libraries, l.libraryID, uiutil.LibraryListID)
}

// SetLibrary shows the library id (uuid.Nil: none); Root calls it with what
// its selection page announced. The WidgetTypes of the library are loaded, and
// what was shown of another one is dropped (task 73).
func (l *Library) SetLibrary(id uuid.UUID) {
	if id == l.libraryID {
		// The editor of the library shown is asked for again — the selection
		// page's Open after the way back, or the first mount that restores it:
		// it opens where it was, the type selected and its screen included
		// (task 84, task 93, task 101).
		return
	}
	if !l.mounted {
		// Not mounted yet: OnMount loads what this remembers.
		l.libraryID = id
		return
	}
	l.selectLibrary(l.compoCtx, id)
}

// selectLibrary shows the library id's Draft; its WidgetTypes are loaded.
func (l *Library) selectLibrary(ctx app.Context, id uuid.UUID) {
	if id == l.libraryID {
		return
	}
	l.libraryID = id
	l.widgetTypes = nil
	l.draftVersions.Forget()
	l.clearSelection()
	l.changes, l.changesLoaded = apiv0.DraftChangesResponse{}, false
	l.undoing, l.redoing = false, false
	l.savedStates, l.savedStatesLoaded = nil, false
	l.savingSavedState = false
	l.historyScreen, l.loadingSavedState = false, 0
	l.screen = screenDetails
	l.typeOrder, l.typeOrderUnavailable = draglist.Order{}, false
	l.typeOrderSeq++
	l.savingTypeOrder = false
	l.contentReplacements, l.appliedReplacements = 0, 0
	l.history.Reset()
	l.draftUnsaved, l.draftStateLoaded = false, false
	uiutil.StoreID(ctx, libraryIDKey, id)
	uiutil.StoreID(ctx, selectedIDKey, uuid.Nil)
	l.loadList(ctx)
	l.loadDraftState(ctx)
	l.loadDraftChanges(ctx)
	l.loadSavedStates(ctx)
	l.loadTypeOrder(ctx)
}

// itemIdx returns the index of the WidgetType id in the list; -1 if absent.
func (l *Library) itemIdx(id uuid.UUID) int {
	return uiutil.IdxByID(l.widgetTypes, id, uiutil.WidgetTypeID)
}

// ── Render ────────────────────────────────────────────────────────────────────

func (l *Library) Render() app.UI {
	body := l.renderEditorPage()
	if l.historyScreen {
		body = l.renderHistoryScreen()
	}
	return app.Div().
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("flex", "1").
		Style("min-width", "0").
		Style("min-height", "0").
		Body(
			app.Style().Text(draglist.CSS("widget-type")+libraryCSS),
			l.renderHeader(),
			body,
			l.renderConfirm(),
		)
}

// renderTypePage is the workspace of one WidgetType (task 95): the details hub,
// or the screen over it that the details opened. It stands in the middle column
// of the editor, between the list and the preview (task 101). The screens add
// no step to the navigation chain (task 96).
func (l *Library) renderTypePage() app.UI {
	switch l.screen {
	case screenHTML:
		return l.renderHTMLScreen()
	case screenScript:
		return l.renderScriptScreen()
	case screenInputPorts:
		return l.renderInputPortsScreen()
	case screenInputData:
		return l.renderInputDataScreen()
	}
	return l.renderTypeDetails()
}
