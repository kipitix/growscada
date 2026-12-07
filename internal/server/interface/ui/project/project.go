package project

import (
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/draglist"
	"github.com/kipitix/growscada/internal/server/interface/ui/savedstates"
	"github.com/kipitix/growscada/internal/server/interface/ui/tagstate"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
	"github.com/kipitix/growscada/internal/server/interface/ui/username"
)

// ── Component ─────────────────────────────────────────────────────────────────

// projectScreen is the screen the Project mode shows (task 98): the scenes and
// their editor, or one of the pages above them — the saved states, the imports
// and the tags. One screen at a time: the panel's buttons toggle them, and an
// open saved states screen is left for the page a button opens. A screen is
// not remembered: a reload and a change of the project return to the scenes.
type projectScreen string

const (
	screenScenes       projectScreen = "scenes"
	screenSavedStates  projectScreen = "saved-states"
	screenImports      projectScreen = "imports"
	screenTags         projectScreen = "tags"
	screenDevices      projectScreen = "devices"
	screenEnvironments projectScreen = "environments"
	screenDeployments  projectScreen = "deployments"
)

type Project struct {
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
	// projectID is the project shown, uuid.Nil if none; content is the client
	// of its content, nil if none (SetProject). The WidgetTypes are those of
	// the saved states the project imports; the libraries are the server's,
	// shown whatever the project, for its imports.
	projectID uuid.UUID
	content   *apiclient.ProjectClient

	// screen is what the mode shows in place of the scenes (task 98);
	// historyReturnsTo is the screen an opened saved states screen returns to
	// when it closes — the scenes, or the page Save was pressed on.
	screen           projectScreen
	historyReturnsTo projectScreen

	widgetTypes []apiv0.WidgetTypeCopyResponse
	libraries   []apiv0.LibraryListResponse
	imports     []apiv0.LibraryImportResponse
	scenes      []apiv0.SceneResponse
	widgets     []apiv0.WidgetResponse
	tags        tagstate.Tags
	// deployment is the Deployment the project runs and deployed says whether
	// it has one; deploymentLoaded is false until the first answer, and
	// deploymentFailed tells a failed read (the running saved state is then
	// unknown, not "not deployed"). The saved state it runs is
	// deployment.SavedStateNumber (task 85_4).
	deployment       apiv0.DeploymentResponse
	deployed         bool
	deploymentLoaded bool
	deploymentFailed bool
	// deploying marks a Deploy in flight; loadingSavedState is
	// the number of the saved state being loaded into the Draft (0: none,
	// task 84).
	deploying         bool
	loadingSavedState int
	// deployments is the list the Deployments page shows, newest first,
	// loaded when it opens and reloaded on deployment_created while it is open.
	// selectedDeployment is the row whose document is shown (0: none) as
	// deploymentDetail, once deploymentDetailLoaded. The Project mode shows no
	// Rollback: it stays in the API and History (task 72_4).
	deployments            []apiv0.DeploymentSummaryResponse
	deploymentsLoaded      bool
	selectedDeployment     int
	deploymentDetail       apiv0.DeploymentResponse
	deploymentDetailLoaded bool
	// ── The project file of the Draft (task 39, ADR 0018; task 104) ─────────
	// pendingProjectFile is the picked file waiting for confirmation,
	// projectFileIssues the problems the server found in it. projectFileBusy
	// marks a request in flight. The saved states page carries them.
	projectFileBusy    bool
	pendingProjectFile *pendingProjectFile
	projectFileIssues  []apiv0.FileIssue
	projectFileDetail  string
	// draftVersions holds the Version of the Draft: every write of its content
	// states it and every content response carries it (ADR 0016). Like the
	// other Versions it is forgotten when the server may have gone back (a
	// resync) and on a conflict, and a response sent before that does not
	// bring the old one back (uiutil.Versions). One number serves the whole
	// Draft — the Scenes, their Widgets, the Tags, the imports —, so it is also
	// what says whether a reread state is newer than the one shown.
	draftVersions uiutil.Versions

	// ── saved states (task 72_2; ADR 0021) ─────────────────────────────────
	// savedStates is the history of the Draft, newest first; savedStatesLoaded is
	// false until its first answer. saveAuthor is the name a Save signs with;
	// savingSavedState marks the request in flight. The name of the saved state
	// being made lives in the history screen alone.
	savedStates         []apiv0.SavedStateResponse
	savedStatesLoaded   bool
	savedStatesReloader uiutil.Reloader
	savingSavedState    bool
	saveAuthor          string
	// draftUnsaved is the unsaved-changes flag of the project's Draft, as the
	// server answers it: its Version is above its Clean Version, the one whose
	// content matched a saved state's (ADR 0016, amendments 2026-11-10 and
	// 2026-11-16; task 74). The editor draws it and never derives it.
	draftUnsaved bool
	// draftStateLoaded is false until the first answer of the Draft's state:
	// the header says nothing about saved changes before it.
	draftStateLoaded bool
	// contentReplacements counts the replacements of the whole Draft (a
	// Discard, a Revert, an opened project file): the first Scene list requested
	// after one is the truth whatever Version it states, so the Scenes shown and
	// the Widgets of the selected one are replaced by it. The replacement answers
	// the Version itself, which the list would then not advance. appliedReplacements
	// is the last one whose list was applied: a list requested after it is an
	// ordinary one again and is judged by its Version (task 72_6).
	contentReplacements uint64
	appliedReplacements uint64
	// history is the screen that draws the saved states, shared with the
	// Library mode; the screen field says whether they are shown (task 98).
	history *savedstates.Screen
	// historyLabels are the labels of the Organization, the menu of every
	// saved state of the history and the filter of the Deploy window;
	// historyLabelsReloader loads them when History or the Deploy window opens
	// and on a label event. historyLabelsLoaded is false until its first
	// answer, so the window never reports an empty list it has not read
	// (task 85_3, task 85_5; ADR 0025).
	historyLabels         []apiv0.LabelResponse
	historyLabelsLoaded   bool
	historyLabelsReloader uiutil.Reloader

	// OnBack is the panel's way back to the selection page (task 84, task 91).
	// Root owns the page and sets it when it builds the mode; a mode nothing
	// wired shows no way back. The project's name is not in the panel: the
	// navigation line above carries it. OnScreen tells Root a screen opened or
	// closed, so its navigation line draws the step (task 91, task 98).
	OnBack   func()
	OnScreen func()

	// ── Import libraries (task 85_6, task 103) ─────────────────────────────
	// The Imports page is the library chooser: every Library of the server is
	// listed, marked with the blue dot of a library the project imports.
	// importLibraryID is the Library whose details are shown (uuid.Nil: none)
	// and whose saved states are importSavedStates, newest first, narrowed by
	// the label importLabel (uuid.Nil: all) — importSavedStatesLoaded is false
	// until its first answer. importsScreen is the pane a phone shows: the list
	// of the Libraries or the details of the one chosen.
	importsScreen             string
	importLibraryID           uuid.UUID
	importSavedStates         []apiv0.SavedStateResponse
	importSavedStatesLoaded   bool
	importSavedStatesReloader uiutil.Reloader
	importLabel               uuid.UUID
	// libraryOrder is the person's order of the Libraries — the same setting
	// the selection page arranges (library_order; ADR 0024) — and
	// libraryOrderSeq makes the answer of a read a newer one overtook stale;
	// libraryOrderUnavailable is true when the server has no such setting, so
	// the list stays in the server's order with no grip. draggingLibrary and
	// dragFromLibrary are the browser drag of a row.
	libraryOrder            draglist.Order
	libraryOrderSeq         uint64
	libraryOrderUnavailable bool
	savingLibraryOrder      bool
	draggingLibrary         bool
	dragFromLibrary         int
	releaseLibraryTouch     func()
	// librariesLoaded is false until the server's libraries were read once:
	// the Import window says nothing of their list before it.
	librariesLoaded bool

	// ── Deploy (task 85_5; ADR 0021, ADR 0025) ─────────────────────────────
	// deploySavedStates is the saved states the deployments window lists,
	// newest first — all of them, or the ones the label deployLabel marks
	// (uuid.Nil: all labels) — and deploySavedStatesLoaded is false until its
	// first answer. A Deploy makes a saved state the running Deployment (task
	// 85_4, task 101).
	deploySavedStates         []apiv0.SavedStateResponse
	deploySavedStatesLoaded   bool
	deploySavedStatesReloader uiutil.Reloader
	deployLabel               uuid.UUID

	// ── DraftChange stack (ADR 0017) ────────────────────────────────────────
	// changes is the state of the Draft's undo/redo stack, read on mount, on a
	// resync, after the content events and after each undo or redo;
	// changesLoaded is false until the first answer, so the buttons stay
	// disabled before it. undoing and redoing mark a command in flight.
	changes       apiv0.DraftChangesResponse
	changesLoaded bool
	undoing       bool
	redoing       bool

	// Coalesce reloads of each server-backed list (see load.go).
	widgetTypesReloader uiutil.Reloader
	draftReloader       uiutil.Reloader
	unsavedReloader     uiutil.Reloader
	changesReloader     uiutil.Reloader
	librariesReloader   uiutil.Reloader
	importsReloader     uiutil.Reloader
	scenesReloader      uiutil.Reloader
	widgetsReloader     uiutil.Reloader
	tagsReloader        uiutil.Reloader
	deployReloader      uiutil.Reloader
	deploymentsReloader uiutil.Reloader
	// onKeyDown listens for Ctrl+Z and Ctrl+Shift+Z while the mode is shown;
	// it is released with the component (noKeyDown). onKeyUp and onBlur end a
	// series of arrow moves at the keyboard or when the window loses focus.
	onKeyDown app.Func
	onKeyUp   app.Func
	onBlur    app.Func
	// staleScenes are the Scenes to reread (loadScene) once the reread in
	// flight on staleScenesReloader is done.
	staleScenes         map[uuid.UUID]struct{}
	staleScenesReloader uiutil.Reloader
	// widgetsReloadDeferred is set when a widget reload arrives mid-drag; it
	// runs once the drag ends so the canvas does not jump under the cursor.
	widgetsReloadDeferred bool

	// confirm is the modal window of a confirmation (task 101): a Tag, a
	// Widget or a Scene going, a saved state loaded over unsaved changes, a
	// Deploy and an import that drops port bindings.
	confirm uiutil.Confirm

	// ── Tags page state (task 98) ───────────────────────────────────────────
	// selectedTagID and creatingTag live while the editor does: leaving the
	// Tags page for the scenes keeps them. tagsScreen is the pane a phone shows
	// — the list, or the properties of the tag chosen —, as the picker's page
	// has it.
	selectedTagID uuid.UUID
	tagsScreen    string
	// tagVersions marks the Tags known to exist, so a Tag list requested
	// before a creation does not drop the new Tag's selection.
	tagVersions uiutil.Versions

	creatingTag bool
	newTagName  string
	newTagType  string
	// newTagDescription and newTagSupplierID are the same fields of the Tag
	// being created (task 102); the zero ID means people write its value.
	newTagDescription string
	newTagSupplierID  uuid.UUID
	// tagEdit is the form of the selected Tag's definition — its name,
	// description, TagType and supplier —, devices the Project's Devices, the
	// choices of a supplier, and editingTagID the row whose name is edited in
	// place, as a Scene's row is (task 102).
	tagEdit         tagEditFields
	devices         []apiv0.DeviceResponse
	devicesReloader uiutil.Reloader
	editingTagID    uuid.UUID
	editingTagName  string
	// deletingTagID is the Tag whose confirmation is open (uuid.Nil: none).
	deletingTagID uuid.UUID

	// ── Devices page state (task 66_2) ──────────────────────────────────────
	// selectedDeviceID and creatingDevice live while the editor does, as the
	// Tag's do; devicesScreen is the pane a phone shows — the list, or the
	// card of the Device chosen. deviceVersions marks the Devices known to
	// exist, so a list requested before a creation does not drop the new
	// Device's selection (as tagVersions does for the Tags).
	selectedDeviceID uuid.UUID
	devicesScreen    string
	creatingDevice   bool
	deviceVersions   uiutil.Versions
	// The form of a new Device: its name, its comment and its protocol (one
	// choice so far); newDeviceNameError is the refusal under the name, and
	// newDeviceError the one under the form.
	newDeviceName      string
	newDeviceComment   string
	newDeviceProtocol  string
	newDeviceNameError string
	newDeviceError     string
	// deviceEdit is the form of the selected Device's card — its name and its
	// comment (the protocol is read-only) —, deviceEditError the refusal under
	// the field that was being written, and editingDeviceID the row whose name
	// is edited in place, as a Tag's row is.
	deviceEdit        deviceEditFields
	deviceEditError   string
	editingDeviceID   uuid.UUID
	editingDeviceName string
	// deletingDeviceID is the Device whose confirmation is open (uuid.Nil:
	// none); the window keeps the server's refusal of the deletion itself.
	deletingDeviceID uuid.UUID
	// deviceTokens is every Device Token of the project, the tokens of Devices
	// the Draft no longer holds included; it is read when the page opens,
	// after each token action and on a resync of the project's stream. The
	// tokens are not content: no Version, no events, no DraftChange.
	deviceTokens         []apiv0.DeviceTokenMetadataResponse
	deviceTokensReloader uiutil.Reloader
	// tokenSecret is the secret an Issue or a Rotate answered, shown once in
	// its window and dropped when the window closes; it is never stored.
	tokenSecret string
	// configRows is the working copy of the selected Device's simulation
	// configuration, parsed from the raw JSON (devices_config.go);
	// configReadable is false when the config is one the form cannot
	// represent, which is then shown read-only and never sent. configError is
	// the server's refusal under the table, and addingConfigRow marks the
	// empty row the "+" opened, whose tick sends the config.
	configRows      []simConfigRow
	configReadable  bool
	configError     string
	addingConfigRow bool

	// ── Environments page state (task 66_3) ────────────────────────────────
	// selectedEnvironmentID and creatingEnvironment live while the editor
	// does, as the Device's do; environmentsScreen is the pane a phone shows —
	// the list, or the card of the Environment chosen. environmentVersions
	// marks the Environments known to exist, so a list requested before a
	// creation does not drop the new Environment's selection.
	selectedEnvironmentID uuid.UUID
	environmentsScreen    string
	creatingEnvironment   bool
	environmentVersions   uiutil.Versions
	// The form of a new Environment: its name and its comment;
	// newEnvironmentNameError is the refusal under the name, and
	// newEnvironmentError the one under the form.
	newEnvironmentName      string
	newEnvironmentComment   string
	newEnvironmentNameError string
	newEnvironmentError     string
	// environmentEdit is the form of the selected Environment's card — its
	// name and its comment — and environmentEditError the refusal under the
	// field that was being written.
	environmentEdit      environmentEditFields
	environmentEditError string
	// deletingEnvironmentID is the Environment whose confirmation is open
	// (uuid.Nil: none); the window keeps the server's refusal of the deletion
	// itself.
	deletingEnvironmentID uuid.UUID
	// environments is the list the page shows; a response of a project no
	// longer shown is dropped by its client.
	environments         []apiv0.EnvironmentResponse
	environmentsReloader uiutil.Reloader
	// environmentDevices are the pairs of the Environment selected, read when
	// it is chosen and reread on their events and on a resync; the Device of a
	// pair is named from the Devices list. pairEditDeviceID is the pair whose
	// parameters are open for an edit, pairParamsText its text as the person
	// typed it and pairParamsError the server's refusal under the field.
	// addingEnvironmentDevice opens the row that adds a pair and
	// newEnvironmentDeviceID is the Device it chooses; with none chosen the
	// first free one stands.
	environmentDevices         []apiv0.EnvironmentDeviceResponse
	environmentDevicesLoaded   bool
	environmentDevicesReloader uiutil.Reloader
	pairEditDeviceID           uuid.UUID
	pairParamsText             string
	pairParamsError            string
	addingEnvironmentDevice    bool
	newEnvironmentDeviceID     uuid.UUID

	// ── The order of the Tags (task 102) ────────────────────────────────────
	// tagOrder is the person's arrangement of the shown Project's Tags — the
	// IDs they placed, first to last — and the Version its next write states.
	// tagOrderSeq makes the answer of a read a newer one overtook stale;
	// tagOrderUnavailable is true when the server has no such setting (an API
	// older than 0.47), so the list stays in the server's order with no grip;
	// savingTagOrder marks a write in flight. draggingTag and dragFromTag are
	// the browser drag of a row.
	tagOrder            draglist.Order
	tagOrderSeq         uint64
	tagOrderUnavailable bool
	savingTagOrder      bool
	draggingTag         bool
	dragFromTag         int
	releaseTagTouch     func()

	selectedSceneID uuid.UUID
	// selectedWidgetIDs is the ordered selection of the Scene's Widgets; the
	// primary — the one the Properties page edits and LocalStorage keeps
	// — is its last element (task 40). A marquee selects in the order of
	// p.widgets, so its primary is the last one it caught.
	selectedWidgetIDs []uuid.UUID

	editingSceneID   uuid.UUID
	editingSceneName string
	// deletingSceneID is the Scene whose confirmation is open (uuid.Nil: none).
	deletingSceneID uuid.UUID

	// ── Properties page editing state (task 101) ───────────────────────────
	sceneEdit sceneEditFields

	dragJustEnded bool // suppresses the canvas OnClick that fires right after mouseup
	dragDidMove   bool // true if mouse moved during the drag; only then suppress the click
	// dragStartGeometry is the dragged widget's geometry before its first
	// move; a drag that ends where it started saves nothing.
	dragStartGeometry widgetGeometry

	// ── Drag: move widget body ──────────────────────────────────────────────
	// A body drag moves the whole selection: dragGroup is the selection as it
	// was when the drag began, dragStartPositions its positions then.
	draggingWidgetID   uuid.UUID
	dragSceneID        uuid.UUID
	dragGroup          []uuid.UUID
	dragStartPositions map[uuid.UUID]apiv0.PositionResponse
	dragStartCliX      float64
	dragStartCliY      float64
	// dragGuides are the alignment guides of the body drag in flight, and
	// dragAltHeld is Alt in it: held, the drag is free of snapping (task 41).
	// dragLastCliX/Y are the pointer's last client position, so pressing or
	// releasing Alt re-applies the drag without another mousemove.
	dragGuides   dragGuides
	dragAltHeld  bool
	dragLastCliX float64
	dragLastCliY float64

	// ── Arrow-key move series (task 40) ─────────────────────────────────────
	// arrowActive is true from the first arrow keydown until the series is
	// flushed: by an arrow keyup, 500 ms without a press, or any other write
	// of the Draft. arrowBase holds the positions the series started from;
	// one PATCH sends the positions it reached.
	arrowActive  bool
	arrowSceneID uuid.UUID
	arrowBase    map[uuid.UUID]apiv0.PositionResponse
	arrowTimer   *time.Timer
	// moveSending is true while a move PATCH is in flight; moveQueue holds the
	// writes that wait for it, so two writes never state the same Version, and
	// moveDraining is true while those writes run: they run now, so they are
	// not queued again.
	moveSending  bool
	moveDraining bool
	moveQueue    []func(app.Context)
	// marquee is the selection rectangle being dragged on empty canvas.
	marquee marqueeState

	// ── Drag: move origin anchor ────────────────────────────────────────────
	// The anchor is moved within the widget in local space; the widget
	// position is adjusted simultaneously to keep the visual bounding-box
	// stationary on screen.
	draggingOriginID uuid.UUID
	originCliX       float64 // client X when drag started
	originCliY       float64 // client Y when drag started
	originStartOX    float64 // origin.X before drag
	originStartOY    float64 // origin.Y before drag
	originStartPosX  float64 // position.X before drag
	originStartPosY  float64 // position.Y before drag
	originDragW      int     // widget width during drag
	originDragH      int     // widget height during drag
	originDragRotDeg float64 // widget rotation during drag

	// ── Drag: rotation handle ───────────────────────────────────────────────
	// Dragging a circle positioned above the origin in local widget space.
	// We store the origin's client-space position and the initial angle so we
	// can compute the angular delta on every mousemove.
	rotatingWidgetID uuid.UUID
	rotOriginCliX    float64 // origin screen position X (client coords)
	rotOriginCliY    float64 // origin screen position Y (client coords)
	rotStartAngle    float64 // atan2 from origin to handle when drag started
	rotStartDeg      float64 // rotation.Degrees before drag

	// ── Drag: resize SE handle ──────────────────────────────────────────────
	resizingWidgetID uuid.UUID
	resizeStartCliX  float64
	resizeStartCliY  float64
	resizeStartW     int
	resizeStartH     int
	resizeStartDeg   float64 // for inverse-rotation delta
	resizeStartE     float64 // canvas X of widget top-left at resize start
	resizeStartF     float64 // canvas Y of widget top-left at resize start
	resizeOriginX    float64 // origin.X at resize start (for position compensation)
	resizeOriginY    float64 // origin.Y at resize start

	// ── Properties panel editing state ─────────────────────────────────────
	widgetEdit widgetEditFields
	// deletingWidgetID is the Widget whose confirmation is open (uuid.Nil:
	// none).
	deletingWidgetID uuid.UUID

	// ── Input simulation (in-memory only, not persisted) ───────────────────
	// simInputs[widgetID][portName] = test value string
	simInputs map[uuid.UUID]map[string]string

	// ── The pages of the selected Scene (task 101) ──────────────────────────
	// sceneScreen is the page shown for the Scene selected — Details, Canvas,
	// Widget Types or Properties; the zero value is Details, the hub a Scene
	// opens on. placingTypeID is the WidgetType whose
	// Widget the next click on the canvas places. sceneClosed is true while the
	// Scenes are shown with no Scene open, so a reread of the list does not
	// select the first one again. detailNameEditing and detailNameValue are the
	// name field of the Details page.
	sceneScreen       scenePage
	placingTypeID     uuid.UUID
	sceneClosed       bool
	detailNameEditing bool
	detailNameValue   string

	// ── The order of the Scenes (task 101) ──────────────────────────────────
	// sceneOrder is the person's arrangement of the shown Project's Scenes —
	// the IDs they placed, first to last — and the Version its next write
	// states. sceneOrderSeq makes the answer of a read a newer one overtook
	// stale; sceneOrderUnavailable is true when the server has no such setting
	// (an API older than 0.46), so the list stays in the server's order with no
	// grip; savingSceneOrder marks a write in flight. draggingScene and
	// dragFromScene are the browser drag of a row.
	sceneOrder            draglist.Order
	sceneOrderSeq         uint64
	sceneOrderUnavailable bool
	savingSceneOrder      bool
	draggingScene         bool
	dragFromScene         int
	releaseSceneTouch     func()

	// ── The layout of the Scene's pages (task 101) ──────────────────────────
	// compact is true on a phone's screen, where the pages of the Scene are
	// shown one at a time; on a desktop screen Widget Types and Properties are
	// panes beside the canvas, opened and closed by their tabs and kept in
	// typesShown and propertiesShown. onResize keeps compact in step with the
	// window (watchWidth).
	compact         bool
	onResize        app.Func
	typesShown      bool
	propertiesShown bool

	// ── Panel resize state ──────────────────────────────────────────────────
	// sceneListWidth is the column of the Scenes; typesWidth and propertiesWidth
	// are the panes on the right of the canvas. resizingPanelSide names the one
	// being dragged: "left" for the list, "types" and "right" for the panes.
	sceneListWidth        int
	typesWidth            int
	propertiesWidth       int
	resizingPanelSide     string
	panelResizeStartX     float64
	panelResizeStartWidth int
}

// LocalStorage keys of the selection, kept per project (selectionKey).
const (
	sceneIDKey    = "project:sceneID"
	widgetIDKey   = "project:widgetID"
	tagIDKey      = "project:tagID"
	deviceIDKey   = "project:deviceID"
	scenePanesKey = "project:scenePanes"
)

func NewProject(client *apiclient.Client) *Project {
	return &Project{
		client:             client,
		screen:             screenScenes,
		sceneScreen:        sceneDetails,
		tagsScreen:         tagsList,
		devicesScreen:      devicesList,
		environmentsScreen: environmentsList,
		dragFromScene:      -1,
		dragFromTag:        -1,
		simInputs:          make(map[uuid.UUID]map[string]string),
		history:            savedstates.New(),
	}
}

func (p *Project) OnMount(ctx app.Context) {
	p.compoCtx, p.mounted = ctx, true
	ctx.ObserveState("theme", &p.ThemeMode)
	p.sceneListWidth = 220
	ctx.LocalStorage().Get("project:sceneListWidth", &p.sceneListWidth)
	p.typesWidth = 280
	ctx.LocalStorage().Get("project:typesWidth", &p.typesWidth)
	p.propertiesWidth = 300
	ctx.LocalStorage().Get("project:propertiesWidth", &p.propertiesWidth)
	p.loadScenePanes(ctx)
	p.watchWidth()

	ctx.LocalStorage().Get(uiutil.AuthorKey, &p.saveAuthor)
	// The User name page writes another name: the next Save signs with it
	// (task 90).
	username.Watch(ctx, &p.saveAuthor)
	p.restoreSelection(ctx)
	p.loadSceneOrder(ctx)
	p.loadTagOrder(ctx)
	p.loadLibraryOrder(ctx)
	p.loadLibraries(ctx)
	p.loadImports(ctx)
	p.loadWidgetTypes(ctx)
	p.loadScenes(ctx)
	if p.selectedSceneID != uuid.Nil {
		p.loadWidgets(ctx) // load widgets for the restored scene immediately
	}
	p.loadTags(ctx)
	p.loadDeploy(ctx)
	p.loadDraftState(ctx)
	p.loadDraftChanges(ctx)
	p.loadSavedStates(ctx)

	p.listenShortcuts()
	p.installSceneTouch()
	p.installTagTouch()
	p.installLibraryTouch()
	p.handleServerEvents(ctx)
}

// OnDismount marks the Project unmounted: a SetProject until the next
// OnMount only remembers the project, whose content that OnMount loads,
// rather than working through the context of an unmounted component.
func (p *Project) OnDismount() {
	p.mounted = false
	p.noKeyDown()
	p.noResize()
	p.uninstallSceneTouch()
	p.uninstallTagTouch()
	p.uninstallLibraryTouch()
}

// SetProject shows the project id (uuid.Nil: none). What was shown of
// another project is dropped, its unsaved edits with it, and the new
// project's selection is restored. Its content is loaded on the
// EventProjectResync of the Bar's stream of it (Root has the Bar follow the
// project of the mode shown, or resync the one it follows already), so no
// event of it published before the stream opens is missed. Before the
// Project is mounted it only remembers the project, whose content OnMount
// loads.
func (p *Project) SetProject(id uuid.UUID) {
	if id == p.projectID {
		// The editor of the project shown is asked for again — the selection
		// page's Open after the way back —, so it opens on the scenes: a screen
		// above them closes, the Scene opened returns to its details, and the
		// saved states do not return to the page they were opened from but to
		// the content the page asks for (task 84, task 98, task 101).
		p.sceneScreen = sceneDetails
		p.placingTypeID = uuid.Nil
		p.cancelDetailName()
		if p.screen != screenScenes {
			p.enterScreen(screenScenes)
			if p.mounted {
				p.compoCtx.Update()
			}
		}
		return
	}
	// A series of arrow moves belongs to the project left: it is sent before
	// its content is dropped, while the selection and the Version still say
	// what to send.
	if p.mounted {
		p.flushMovesBeforeProjectChange(p.compoCtx)
	}
	p.projectID, p.content = id, nil
	if id != uuid.Nil {
		p.content = p.client.Project(id)
	}
	if !p.mounted {
		return
	}
	ctx := p.compoCtx
	p.scenes, p.widgets, p.tags = nil, nil, tagstate.Tags{}
	p.widgetTypes, p.imports = nil, nil
	p.deployment, p.deployed, p.deploymentLoaded, p.deploymentFailed = apiv0.DeploymentResponse{}, false, false, false
	p.deploying, p.loadingSavedState = false, 0
	p.screen, p.historyReturnsTo = screenScenes, screenScenes
	p.sceneScreen = sceneDetails
	p.sceneClosed = false
	p.placingTypeID = uuid.Nil
	p.cancelDetailName()
	p.tagsScreen = tagsList
	p.deployments, p.deploymentsLoaded = nil, false
	p.selectedDeployment = 0
	p.deploymentDetail, p.deploymentDetailLoaded = apiv0.DeploymentResponse{}, false
	p.projectFileBusy = false
	p.pendingProjectFile = nil
	p.projectFileIssues, p.projectFileDetail = nil, ""
	p.changes, p.changesLoaded = apiv0.DraftChangesResponse{}, false
	p.undoing, p.redoing = false, false
	p.savedStates, p.savedStatesLoaded = nil, false
	p.savingSavedState = false
	p.history.Reset()
	p.draftUnsaved, p.draftStateLoaded = false, false
	p.contentReplacements, p.appliedReplacements = 0, 0
	p.deploySavedStates, p.deploySavedStatesLoaded, p.deployLabel = nil, false, uuid.Nil
	p.importLibraryID, p.importLabel = uuid.Nil, uuid.Nil
	p.importSavedStates, p.importSavedStatesLoaded = nil, false
	p.importsScreen = importsList
	p.libraryOrder, p.libraryOrderUnavailable, p.savingLibraryOrder = draglist.Order{}, false, false
	p.draggingLibrary, p.dragFromLibrary = false, -1
	p.loadLibraryOrder(ctx)
	p.draftVersions.Forget()
	p.tagVersions.Forget()
	clear(p.staleScenes)
	p.widgetsReloadDeferred = false
	p.dragGuides, p.dragAltHeld = dragGuides{}, false
	p.restoreSelection(ctx)
	p.sceneOrder, p.sceneOrderUnavailable, p.savingSceneOrder = draglist.Order{}, false, false
	p.draggingScene, p.dragFromScene = false, -1
	p.loadSceneOrder(ctx)
	p.tagOrder, p.tagOrderUnavailable, p.savingTagOrder = draglist.Order{}, false, false
	p.draggingTag, p.dragFromTag = false, -1
	p.loadTagOrder(ctx)
	p.devices = nil
	p.devicesScreen = devicesList
	p.creatingDevice = false
	p.deviceVersions.Forget()
	p.newDeviceName, p.newDeviceComment, p.newDeviceProtocol = "", "", ""
	p.newDeviceNameError, p.newDeviceError = "", ""
	p.deviceEdit = deviceEditFields{}
	p.deviceEditError = ""
	p.editingDeviceID, p.editingDeviceName = uuid.Nil, ""
	p.deletingDeviceID = uuid.Nil
	p.deviceTokens = nil
	p.tokenSecret = ""
	p.configRows, p.configReadable = nil, false
	p.configReadable, p.configError, p.addingConfigRow = false, "", false
	p.environments = nil
	p.environmentsScreen = environmentsList
	p.selectedEnvironmentID = uuid.Nil
	p.creatingEnvironment = false
	p.environmentVersions.Forget()
	p.newEnvironmentName, p.newEnvironmentComment = "", ""
	p.newEnvironmentNameError, p.newEnvironmentError = "", ""
	p.environmentEdit = environmentEditFields{}
	p.environmentEditError = ""
	p.deletingEnvironmentID = uuid.Nil
	p.environmentDevices, p.environmentDevicesLoaded = nil, false
	p.pairEditDeviceID, p.pairParamsText, p.pairParamsError = uuid.Nil, "", ""
	p.addingEnvironmentDevice, p.newEnvironmentDeviceID = false, uuid.Nil
	p.widgetEdit = widgetEditFields{}
	p.sceneEdit = sceneEditFields{}
	p.editingSceneID, p.editingSceneName = uuid.Nil, ""
	p.creatingTag, p.newTagName, p.newTagType = false, "", ""
	p.newTagDescription, p.newTagSupplierID = "", uuid.Nil
	p.editingTagID, p.editingTagName = uuid.Nil, ""
	p.tagEdit = tagEditFields{}
	p.simInputs = make(map[uuid.UUID]map[string]string)
	// Root calls it, so nothing marks this component for an update.
	ctx.Update()
}

// selectionKey is the LocalStorage key base of the project shown.
func (p *Project) selectionKey(base string) string { return base + ":" + p.projectID.String() }

// restoreSelection reads the selection of the project shown from
// LocalStorage.
func (p *Project) restoreSelection(ctx app.Context) {
	p.selectedSceneID = uiutil.LoadID(ctx, p.selectionKey(sceneIDKey))
	p.selectedWidgetIDs = nil
	// LocalStorage keeps the primary alone: after a reload one Widget is
	// selected (task 40).
	if id := uiutil.LoadID(ctx, p.selectionKey(widgetIDKey)); id != uuid.Nil {
		p.selectedWidgetIDs = []uuid.UUID{id}
	}
	p.selectedTagID = uiutil.LoadID(ctx, p.selectionKey(tagIDKey))
	p.selectedDeviceID = uiutil.LoadID(ctx, p.selectionKey(deviceIDKey))
}

// ── Input simulation ──────────────────────────────────────────────────────────

// setSimInput sets the Simulate Inputs value of port on the widget wid.
func (p *Project) setSimInput(wid uuid.UUID, port, value string) {
	if p.simInputs[wid] == nil {
		p.simInputs[wid] = make(map[string]string)
	}
	p.simInputs[wid][port] = value
}

// ── Widget selection helpers ──────────────────────────────────────────────────
//
// The selection is an ordered set of IDs whose last element is primary (see
// Project.selectedWidgetIDs); selection.go holds its operations.

// ── Lookups ───────────────────────────────────────────────────────────────────

func (p *Project) sceneIdx(id uuid.UUID) int { return uiutil.IdxByID(p.scenes, id, uiutil.SceneID) }

func (p *Project) findScene(id uuid.UUID) (apiv0.SceneResponse, bool) {
	return uiutil.FindByID(p.scenes, id, uiutil.SceneID)
}

func (p *Project) selectedWidgetIdx() int {
	if id, ok := p.singleSelected(); ok {
		return uiutil.IdxByID(p.widgets, id, uiutil.WidgetID)
	}
	return -1
}

// findWidget returns the current live widget data by ID. Use it inside event
// handler closures instead of the closure-captured `w`, because go-app may
// not re-attach handlers when only the transform changes, leaving `w` stale
// across drags.
func (p *Project) findWidget(id uuid.UUID) (apiv0.WidgetResponse, bool) {
	return uiutil.FindByID(p.widgets, id, uiutil.WidgetID)
}

func (p *Project) widgetTypeByID(id uuid.UUID) (apiv0.WidgetTypeCopyResponse, bool) {
	return uiutil.FindByID(p.widgetTypes, id, uiutil.WidgetTypeCopyID)
}

func (p *Project) findTag(id uuid.UUID) (apiv0.TagResponse, bool) {
	return p.tags.Find(id)
}

func (p *Project) findDevice(id uuid.UUID) (apiv0.DeviceResponse, bool) {
	return uiutil.FindByID(p.devices, id, uiutil.DeviceID)
}

func (p *Project) findEnvironment(id uuid.UUID) (apiv0.EnvironmentResponse, bool) {
	return uiutil.FindByID(p.environments, id, uiutil.EnvironmentID)
}

// ── Render ────────────────────────────────────────────────────────────────────

func (p *Project) Render() app.UI {
	if p.content == nil {
		return uiutil.NoProject()
	}
	return app.Div().
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("flex", "1").
		Style("min-height", "0").
		Style("overflow", "hidden").
		Body(
			app.Style().Text(panelCSS),
			p.renderDeployBar(),
			p.renderScreen(),
			p.renderConfirm(),
		)
}

// renderConfirm draws the modal confirmation of the mode and refreshes the
// question of a deletion from the entity shown: a rename elsewhere while the
// window is open updates the name it asks to type (task 102).
func (p *Project) renderConfirm() app.UI {
	switch {
	case p.deletingTagID != uuid.Nil:
		if t, ok := p.findTag(p.deletingTagID); ok {
			p.setConfirmName(`Delete the tag "`+t.Name+`"?`, t.Name)
		}
	case p.deletingDeviceID != uuid.Nil:
		if d, ok := p.findDevice(p.deletingDeviceID); ok {
			p.setConfirmName(`Delete the device "`+d.Name+`"?`, d.Name)
		}
	case p.deletingEnvironmentID != uuid.Nil:
		if e, ok := p.findEnvironment(p.deletingEnvironmentID); ok {
			p.setConfirmName(`Delete the environment "`+e.Name+`"?`, e.Name)
			// The pairs may answer after the window opened: the count it names
			// follows them (task 66_3).
			p.confirm.Message = p.environmentDeleteExplanation()
		}
	case p.deletingSceneID != uuid.Nil:
		if sc, ok := p.findScene(p.deletingSceneID); ok {
			p.setConfirmName(`Delete the scene "`+sc.Name+`"?`, sc.Name)
		}
	case p.deletingWidgetID != uuid.Nil:
		if w, ok := p.findWidget(p.deletingWidgetID); ok {
			p.confirm.Title = `Delete the widget "` + w.Name + `"?`
		}
	}
	return p.confirm.Render()
}

// setConfirmName states the question of a deletion and the name it asks to
// type; a name that changed after the window opened clears its refusal.
func (p *Project) setConfirmName(title, name string) {
	if p.confirm.Name != name {
		p.confirm.Error = ""
	}
	p.confirm.Title, p.confirm.Name = title, name
}

// renderScreen draws what the mode shows below the panel: the scenes and their
// editor, or one of the pages above them (task 98). The panel stays the same on
// every screen — Save, Undo/Redo and the right actions work on the one Draft.
func (p *Project) renderScreen() app.UI {
	switch p.screen {
	case screenSavedStates:
		return p.renderHistoryScreen()
	case screenImports:
		return p.renderImportsPage()
	case screenTags:
		return p.renderTagsPage()
	case screenDevices:
		return p.renderDevicesPage()
	case screenEnvironments:
		return p.renderEnvironmentsPage()
	case screenDeployments:
		return p.renderDeploymentsPage()
	}
	return p.renderScenesContent()
}

// ── Screens above the scenes (task 98) ──────────────────────────────────────

// toggleDeployments opens the Deployments page, or returns to the scenes when
// it is the page shown (task 101).
func (p *Project) toggleDeployments(ctx app.Context) {
	if p.screen == screenDeployments {
		p.closeDeploymentsPage()
		return
	}
	p.openDeploymentsPage(ctx)
}

// toggleScenes returns to the scenes, the screen the mode opens on: the button
// that stands between the Imports and the Tags closes the page it is on and
// shows nothing else (task 101).
func (p *Project) toggleScenes(ctx app.Context) {
	if p.screen == screenScenes {
		// A Scene open above the list closes with the button, as the `Scenes`
		// step of the navigation line does: the button is the way back from a
		// Scene to the list (task 101).
		if p.selectedSceneID != uuid.Nil {
			p.closeScene(ctx)
		}
		return
	}
	p.enterScreen(screenScenes)
	ctx.Update()
}

// toggleImports opens the Imports page, or returns to the scenes when it is
// the screen shown: the panel's button is both ways.
func (p *Project) toggleImports(ctx app.Context) {
	p.showScreen(ctx, screenImports)
}

// toggleTags opens the Tags page, or returns to the scenes when it is the
// screen shown.
func (p *Project) toggleTags(ctx app.Context) {
	p.showScreen(ctx, screenTags)
}

// toggleDevices opens the Devices page, or returns to the scenes when it is
// the screen shown (task 66_2).
func (p *Project) toggleDevices(ctx app.Context) {
	p.showScreen(ctx, screenDevices)
}

// toggleEnvironments opens the Environments page, or returns to the scenes when
// it is the screen shown (task 66_3).
func (p *Project) toggleEnvironments(ctx app.Context) {
	p.showScreen(ctx, screenEnvironments)
}

// showScreen switches the mode to one of its screens: pressing the button of
// the screen shown returns to the scenes, and one screen at a time is shown —
// an open saved states screen closes with its own way back (task 98).
func (p *Project) showScreen(ctx app.Context, screen projectScreen) {
	if p.screen == screen {
		screen = screenScenes
	}
	p.enterScreen(screen)
	switch p.screen {
	case screenTags:
		// The choices of a Tag's supplier (task 102).
		p.loadDevices(ctx)
	case screenDevices:
		// The Devices of the page and the tokens of the project (task 66_2).
		p.loadDevices(ctx)
		p.loadDeviceTokens(ctx)
	case screenEnvironments:
		// The Environments of the page, the Devices that name its pairs and
		// the pairs of the Environment still selected (task 66_3).
		p.loadEnvironments(ctx)
		p.loadDevices(ctx)
		p.loadEnvironmentDevices(ctx)
	case screenImports:
		// The chooser lists every Library of the server, with the person's
		// order and what the Project imports (task 103).
		p.loadLibraries(ctx)
		p.loadLibraryOrder(ctx)
		p.loadImports(ctx)
		p.loadHistoryLabels(ctx)
	}
	ctx.Update()
}

// enterScreen switches to screen without the toggle of showScreen: the Import
// libraries window opens on the page it belongs to, whatever was shown, and one
// screen at a time stays open (task 98).
func (p *Project) enterScreen(screen projectScreen) {
	if p.screen == screenSavedStates {
		p.history.Reset()
	}
	if p.screen == screenSavedStates && screen != screenSavedStates {
		// A picked file is a one-off: leaving the saved states page drops it, so
		// it never opens behind another page (task 104).
		p.clearPickedProjectFile()
	}
	if p.screen == screenDeployments && screen != screenDeployments {
		p.clearDeploymentSelection()
	}
	p.screen = screen
	if screen != screenSavedStates {
		p.historyReturnsTo = screenScenes
	}
	p.onScreen()
}

// closeScreen returns from the screen above the scenes to the scenes, as the
// panel's arrow and the name step of the navigation line do; the saved states
// return to the screen they were opened from (task 98).
func (p *Project) closeScreen() {
	if p.screen == screenSavedStates {
		p.closeHistory()
		return
	}
	if p.screen == screenScenes {
		return
	}
	// A phone shows a page one pane at a time: its arrow closes the details of
	// a Tag or of an imported Library to the list before it closes the page
	// (task 102, task 103).
	if p.compact && p.closePhonePane() {
		p.onScreen()
		if p.mounted {
			p.compoCtx.Update()
		}
		return
	}
	p.screen = screenScenes
	p.onScreen()
	if p.mounted {
		p.compoCtx.Update()
	}
}

// closePhonePane closes the details pane of the screen shown to its list, the
// way a phone's arrow steps up one level; false when the screen has no such
// pane open. It names neither the Tag nor the Library: the selection stays on
// the row (task 102, task 103).
func (p *Project) closePhonePane() bool {
	switch p.screen {
	case screenTags:
		if p.tagsScreen == tagsDetails && (p.creatingTag || p.selectedTagID != uuid.Nil) {
			p.backToTagList()
			return true
		}
	case screenImports:
		if p.importsScreen == importsDetails && p.importLibraryID != uuid.Nil {
			p.backToImportsList()
			return true
		}
	case screenDevices:
		if p.devicesScreen == devicesDetails && (p.creatingDevice || p.selectedDeviceID != uuid.Nil) {
			p.backToDeviceList()
			return true
		}
	case screenEnvironments:
		if p.environmentsScreen == environmentsDetails && (p.creatingEnvironment || p.selectedEnvironmentID != uuid.Nil) {
			p.backToEnvironmentList()
			return true
		}
	}
	return false
}

// ScreenShown names the screen the mode shows above the scenes and where the
// name step above it returns, both "" while the scenes themselves are shown:
// Root draws the step and its way back (task 91, task 98). The saved states
// return to the screen they were opened from, a page to the scenes.
func (p *Project) ScreenShown() (string, string) {
	switch p.screen {
	case screenSavedStates:
		return "Saved states", p.historyReturnName()
	case screenImports:
		return "Imports", "the scenes"
	case screenTags:
		return "Tags", "the scenes"
	case screenDevices:
		return "Devices", "the scenes"
	case screenEnvironments:
		return "Environments", "the scenes"
	case screenDeployments:
		return "Deployments", "the scenes"
	}
	return "", ""
}

// saveResizedWidth keeps the width of the panel the person dragged, so a
// reload brings the workspace back as they left it (task 101).
func (p *Project) saveResizedWidth(ctx app.Context) {
	switch p.resizingPanelSide {
	case "left":
		ctx.LocalStorage().Set("project:sceneListWidth", p.sceneListWidth)
	case "types":
		ctx.LocalStorage().Set("project:typesWidth", p.typesWidth)
	case "right":
		ctx.LocalStorage().Set("project:propertiesWidth", p.propertiesWidth)
	}
}

func (p *Project) renderPanelDivider() app.UI {
	return app.Div().
		Attr("data-scene-divider", "true").
		Attr("role", "separator").
		Attr("aria-orientation", "vertical").
		Attr("aria-label", "Resize the scene list").
		Style("width", "5px").
		Style("flex-shrink", "0").
		Style("cursor", "col-resize").
		Style("background", "var(--border)").
		Style("user-select", "none").
		OnMouseDown(func(ctx app.Context, e app.Event) {
			e.PreventDefault()
			p.resizingPanelSide = "left"
			p.panelResizeStartX = e.Get("clientX").Float()
			p.panelResizeStartWidth = p.sceneListWidth
		}, app.EventScope("panel-divider"))
}

func (p *Project) renderScenesContent() app.UI {
	// The Scenes are the content of the page: a phone shows the list alone
	// until a Scene is opened, then the Scene's page alone (task 101).
	screen := "list"
	if p.selectedSceneID != uuid.Nil {
		screen = "scene"
	}
	return app.Div().
		Attr("data-scenes-page", "true").
		Attr("data-screen", screen).
		Style("display", "flex").
		Style("flex", "1").
		Style("min-height", "0").
		Style("overflow", "hidden").
		Style("gap", "0").
		// ── Drag handlers live here so they capture mouse events across the
		// entire Project panel regardless of which scene/canvas is active.
		// Previously these were on the canvas div, which caused drag to break
		// on smaller scenes (e.g. 1280×720) when the mouse left the canvas.
		OnMouseMove(func(ctx app.Context, e app.Event) {
			// A selection rectangle follows the pointer over the whole panel,
			// also outside the canvas; the released button ends it.
			if p.marquee.active {
				if e.Get("buttons").Int() == 0 {
					if p.finishMarquee(ctx) {
						p.dragJustEnded = true
					}
				} else {
					e.PreventDefault()
					p.updateMarquee(e)
				}
				return
			}
			anyDrag := p.isInteracting() || p.resizingPanelSide != ""
			if !anyDrag {
				return
			}
			// Mouse button released outside this element — cancel all drags.
			if e.Get("buttons").Int() == 0 {
				p.saveResizedWidth(ctx)
				p.resizingPanelSide = ""
				p.finalizeAllDrags(ctx)
				return
			}
			e.PreventDefault()

			clientX := e.Get("clientX").Float()
			clientY := e.Get("clientY").Float()

			// Resize the list of the Scenes or one of the panes beside the
			// canvas. A divider on the left of a pane moves it: dragging left
			// widens the pane.
			if p.resizingPanelSide != "" {
				dx := int(clientX - p.panelResizeStartX)
				switch p.resizingPanelSide {
				case "left":
					newW := p.panelResizeStartWidth + dx
					if newW < 100 {
						newW = 100
					} else if newW > 480 {
						newW = 480
					}
					p.sceneListWidth = newW
				case "types":
					newW := p.panelResizeStartWidth - dx
					if newW < 200 {
						newW = 200
					} else if newW > 480 {
						newW = 480
					}
					p.typesWidth = newW
				case "right":
					newW := p.panelResizeStartWidth - dx
					if newW < 220 {
						newW = 220
					} else if newW > 700 {
						newW = 700
					}
					p.propertiesWidth = newW
				}
			}

			// Mark that a real drag occurred (not just a mousedown+mouseup click),
			// remembering the widget as it was before the first move.
			if id := p.draggedWidgetID(); id != uuid.Nil {
				if !p.dragDidMove {
					if w, ok := p.findWidget(id); ok {
						p.dragStartGeometry = geometryOf(w)
					}
				}
				p.dragDidMove = true
			}

			// Move widget body: the whole selection rides on the same delta,
			// each Widget from the position it had when the drag began. Alt
			// frees the drag of the alignment guides and their snapping.
			if p.draggingWidgetID != uuid.Nil {
				p.dragAltHeld = e.Get("altKey").Bool()
				p.moveWidgetDrag(clientX, clientY)
			}

			// Move origin anchor; compensate position to keep widget visually stationary.
			// Screen delta (dx,dy) is rotated into widget-local space to get the local
			// origin delta; position is then compensated so the matrix e/f stays fixed.
			if p.draggingOriginID != uuid.Nil {
				dx := clientX - p.originCliX
				dy := clientY - p.originCliY
				rad := p.originDragRotDeg * math.Pi / 180
				cosA := math.Cos(rad)
				sinA := math.Sin(rad)
				// Rotate screen delta into widget-local coordinate axes.
				dOxPx := cosA*dx + sinA*dy
				dOyPx := -sinA*dx + cosA*dy
				newOX := math.Max(0, math.Min(1, p.originStartOX+dOxPx/float64(p.originDragW)))
				newOY := math.Max(0, math.Min(1, p.originStartOY+dOyPx/float64(p.originDragH)))
				// Use clamped pixel deltas for position compensation.
				dOx := (newOX - p.originStartOX) * float64(p.originDragW)
				dOy := (newOY - p.originStartOY) * float64(p.originDragH)
				newPosX := p.originStartPosX - dOx*(1-cosA) - dOy*sinA
				newPosY := p.originStartPosY - dOy*(1-cosA) + dOx*sinA
				for i := range p.widgets {
					if p.widgets[i].ID == p.draggingOriginID {
						p.widgets[i].Origin.X = newOX
						p.widgets[i].Origin.Y = newOY
						p.widgets[i].Position.X = newPosX
						p.widgets[i].Position.Y = newPosY
						if id, single := p.singleSelected(); single && id == p.draggingOriginID {
							f := widgetEditFieldsOf(p.widgets[i])
							p.widgetEdit.originX, p.widgetEdit.originY = f.originX, f.originY
							p.widgetEdit.posX, p.widgetEdit.posY = f.posX, f.posY
						}
						break
					}
				}
			}

			// Rotate widget around origin
			if p.rotatingWidgetID != uuid.Nil {
				dx := clientX - p.rotOriginCliX
				dy := clientY - p.rotOriginCliY
				currentAngle := math.Atan2(dy, dx)
				delta := currentAngle - p.rotStartAngle
				newDeg := math.Mod(p.rotStartDeg+delta*180/math.Pi, 360)
				if newDeg < 0 {
					newDeg += 360
				}
				for i := range p.widgets {
					if p.widgets[i].ID == p.rotatingWidgetID {
						p.widgets[i].Rotation.Degrees = newDeg
						if id, single := p.singleSelected(); single && id == p.rotatingWidgetID {
							p.widgetEdit.rotation = widgetEditFieldsOf(p.widgets[i]).rotation
						}
						break
					}
				}
			}

			// Resize widget via SE handle (inverse-rotation corrected).
			// After computing the new size we also recompute posX/posY so
			// that the canvas-space top-left corner (e, f) stays fixed,
			// preventing the widget from shifting when it is rotated and the
			// origin is not at (0, 0).
			if p.resizingWidgetID != uuid.Nil {
				dx := clientX - p.resizeStartCliX
				dy := clientY - p.resizeStartCliY
				rad := p.resizeStartDeg * math.Pi / 180
				cosA := math.Cos(rad)
				sinA := math.Sin(rad)
				dxLocal := dx*cosA + dy*sinA
				dyLocal := -dx*sinA + dy*cosA
				const minSize = 20
				newW := p.resizeStartW + int(math.Round(dxLocal))
				newH := p.resizeStartH + int(math.Round(dyLocal))
				if newW < minSize {
					newW = minSize
				}
				if newH < minSize {
					newH = minSize
				}
				// Compensate position so the top-left canvas corner is unchanged.
				newOx := p.resizeOriginX * float64(newW)
				newOy := p.resizeOriginY * float64(newH)
				newPosX := p.resizeStartE - newOx*(1-cosA) - sinA*newOy
				newPosY := p.resizeStartF + sinA*newOx - newOy*(1-cosA)
				for i := range p.widgets {
					if p.widgets[i].ID == p.resizingWidgetID {
						p.widgets[i].Size.Width = newW
						p.widgets[i].Size.Height = newH
						p.widgets[i].Position.X = newPosX
						p.widgets[i].Position.Y = newPosY
						if id, single := p.singleSelected(); single && id == p.resizingWidgetID {
							f := widgetEditFieldsOf(p.widgets[i])
							p.widgetEdit.width, p.widgetEdit.height = f.width, f.height
							p.widgetEdit.posX, p.widgetEdit.posY = f.posX, f.posY
						}
						break
					}
				}
			}
		}).
		OnMouseUp(func(ctx app.Context, e app.Event) {
			if p.marquee.active {
				if p.finishMarquee(ctx) {
					p.dragJustEnded = true
				}
				return
			}
			p.saveResizedWidth(ctx)
			p.resizingPanelSide = ""
			p.finalizeAllDrags(ctx)
		}).
		Body(
			app.Style().Text(scenesPageCSS+sceneDragCSS),
			p.renderSceneList(),
			p.renderPanelDivider(),
			p.renderSceneWorkspace(),
		)
}
