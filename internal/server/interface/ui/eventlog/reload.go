package eventlog

import (
	"github.com/google/uuid"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/tagstate"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// ReloadTargets says which server-backed lists an event makes stale.
// It is the single routing table of the parts that show server data (the
// project switcher of Root, Library, Project); each reloads the lists it
// shows. Libraries are the server's with the WidgetTypes of their Drafts
// (WidgetTypes); LibraryImports (the selected project's imports and the
// WidgetTypes of the saved states they name), Scenes, Widgets and Tags are those
// of the selected project. Deploy is the Project mode's deployment state (the
// Deployment it runs and whether the Draft differs from it). Operation reads
// none of these: it follows the Journal from a Player of its own (ADR 0020).
type ReloadTargets struct {
	Projects, Libraries, WidgetTypes, LibraryImports, Scenes, Widgets, Tags, Deploy, SavedStates bool
	// Devices are the selected project's Devices: the choices of a Tag's
	// supplier (task 102) and the list of the Devices page (task 66_2).
	Devices bool
	// Environments are the selected project's Environments: the list of the
	// Environments page (task 66_3). EnvironmentPairs are the pairs of any
	// Environment — an event that does not name one —, while Environment is
	// the pairs of that one Environment; uuid.Nil if none. The list of
	// Environments is not: only environment events and a resync change it.
	Environments     bool
	EnvironmentPairs bool
	Environment      uuid.UUID
	// Labels is the server's labels (task 85_2): a label change is the
	// server's event, and the Labels page rereads its list on it.
	Labels bool
	// Scene is the one Scene whose own state and Widgets are stale (a Widget
	// of it changed, which bumps its version without a scene event); uuid.Nil
	// if none. The list of Scenes is not: only scene events and a resync
	// change it.
	Scene uuid.UUID
}

// WidgetsOf reports whether the Widgets of the Scene selected (uuid.Nil: none)
// are stale: those of any Scene, or of this one.
func (t ReloadTargets) WidgetsOf(selected uuid.UUID) bool {
	return t.Widgets || (t.Scene != uuid.Nil && t.Scene == selected)
}

// EnvironmentPairsOf reports whether the pairs of the Environment selected
// (uuid.Nil: none) are stale: those of any Environment — an event that does not
// name one — or of this one (task 66_3).
func (t ReloadTargets) EnvironmentPairsOf(selected uuid.UUID) bool {
	return t.EnvironmentPairs || (t.Environment != uuid.Nil && t.Environment == selected)
}

// DraftChanged reports whether the event may have changed a Draft's DraftChange
// stack (ADR 0017): every write of its content is one change, and a Discard
// clears the stack. A Deploy takes a snapshot and changes no Draft, so it leaves
// the stack as it is (task 72_4). Such an event is what the modes
// reread the stack on, alongside a resync; an event of the Draft's lifecycle
// alone (a Project or Library renamed or deleted) is not.
func (t ReloadTargets) DraftChanged() bool {
	return t.Tags || t.Scenes || t.Widgets || t.LibraryImports || t.WidgetTypes || t.Devices ||
		t.Environments || t.EnvironmentPairs || t.Environment != uuid.Nil || t.Scene != uuid.Nil
}

// AllTargets is every list.
var AllTargets = ReloadTargets{Projects: true, Libraries: true, WidgetTypes: true, LibraryImports: true, Scenes: true, Widgets: true, Tags: true, Devices: true, Environments: true, EnvironmentPairs: true, Deploy: true, SavedStates: true, Labels: true}

// The lists of each stream: what its resync reloads, since the events it
// published while disconnected are lost.
var (
	serverTargets  = ReloadTargets{Projects: true, Libraries: true, WidgetTypes: true, SavedStates: true, Labels: true}
	projectTargets = ReloadTargets{LibraryImports: true, Scenes: true, Widgets: true, Tags: true, Devices: true, Environments: true, EnvironmentPairs: true, Deploy: true, SavedStates: true}
)

// ReloadTargetsFor routes an event of the streams (or EventResync,
// EventProjectResync) by its Type. tag_updated with the Tag's new state makes
// nothing stale: the modes apply the state themselves.
func ReloadTargetsFor(ev apiv0.Event) ReloadTargets {
	switch ev.Type {
	case EventResync:
		return serverTargets
	case EventProjectResync:
		return projectTargets
	case apiv0.EventSavedStateCreated, apiv0.EventSavedStateTitleUpdated:
		// A Save or a rename changes the history alone: no content of the
		// Draft and no DraftChange stack (task 72_2; ADR 0021).
		return ReloadTargets{SavedStates: true}
	case apiv0.EventDeploymentCreated:
		// The Deployment the Project runs changed: Project refreshes its badge;
		// nothing of the Draft is touched. Operation does not read this stream
		// (ADR 0020).
		return ReloadTargets{Deploy: true}
	case apiv0.EventLabelCreated, apiv0.EventLabelUpdated, apiv0.EventLabelDeleted,
		apiv0.EventLabelAssigned, apiv0.EventLabelUnassigned:
		// A label or one of its assignments changed: the Labels page rereads
		// its list and the history its chips and the label's count. No mode's
		// content changes (task 85_2, task 85_3; ADR 0025).
		return ReloadTargets{Labels: true}
	case apiv0.EventProjectCreated, apiv0.EventProjectUpdated, apiv0.EventProjectDeleted:
		// A Project was made, renamed or removed: the mode rereads the list.
		return ReloadTargets{Projects: true, Deploy: true}
	case apiv0.EventWidgetTypeCreated, apiv0.EventWidgetTypeUpdated, apiv0.EventWidgetTypeDeleted:
		return ReloadTargets{WidgetTypes: true}
	case apiv0.EventLibraryCreated, apiv0.EventLibraryUpdated, apiv0.EventLibraryDeleted:
		return ReloadTargets{Libraries: true, WidgetTypes: true}
	case apiv0.EventLibraryImportCreated, apiv0.EventLibraryImportUpdated, apiv0.EventLibraryImportDeleted:
		return ReloadTargets{LibraryImports: true, Libraries: true}
	case apiv0.EventSceneCreated, apiv0.EventSceneUpdated, apiv0.EventSceneDeleted:
		return ReloadTargets{Scenes: true}
	case apiv0.EventWidgetCreated, apiv0.EventWidgetUpdated, apiv0.EventWidgetDeleted:
		// The only place scene_id is read.
		if sceneID := uiutil.ParseID(ev.SceneID); sceneID != uuid.Nil {
			return ReloadTargets{Scene: sceneID}
		}
		// Not knowing the Scene, every Scene (the widget change bumped its
		// version) and the shown Widgets may be stale.
		return ReloadTargets{Scenes: true, Widgets: true}
	case apiv0.EventTagUpdated:
		if ev.Tag != nil {
			return ReloadTargets{}
		}
		return ReloadTargets{Tags: true}
	case apiv0.EventTagCreated, apiv0.EventTagDeleted, apiv0.EventTagDefinitionUpdated:
		return ReloadTargets{Tags: true}
	case apiv0.EventDeviceCreated, apiv0.EventDeviceUpdated, apiv0.EventDeviceDeleted:
		// A Tag's supplier chooses from them (task 102).
		return ReloadTargets{Devices: true}
	case apiv0.EventEnvironmentCreated, apiv0.EventEnvironmentUpdated, apiv0.EventEnvironmentDeleted:
		// An Environment was made, renamed or removed: the Environments page
		// rereads its list (task 66_3).
		return ReloadTargets{Environments: true}
	case apiv0.EventEnvironmentDeviceCreated, apiv0.EventEnvironmentDeviceUpdated, apiv0.EventEnvironmentDeviceDeleted:
		// A pair of an Environment changed: the pairs of that Environment are
		// stale, and an event that names none makes every pair list stale
		// (task 66_3). A Device is the choice of a Tag's supplier (task 102).
		if environmentID := uiutil.ParseID(ev.EnvironmentID); environmentID != uuid.Nil {
			return ReloadTargets{Environment: environmentID}
		}
		return ReloadTargets{EnvironmentPairs: true}
	}
	// The Library events make nothing of a Project stale: a Project sees a
	// Library only through the saved state it imports, whose switch is an
	// import event.
	return ReloadTargets{}
}

// ApplyToTags returns tags with what ev tells of them by itself: the Tag's new
// state a tag_updated carries; on a resync of the project's stream, the
// seqs forgotten, since the server may have gone back. What ev makes
// stale is ReloadTargetsFor's.
func ApplyToTags(tags tagstate.Tags, ev apiv0.Event) tagstate.Tags {
	switch {
	case ev.Type == apiv0.EventTagUpdated && ev.Tag != nil:
		return tags.Apply(*ev.Tag)
	case ev.Type == EventProjectResync:
		return tags.ForgetSeqs()
	}
	return tags
}
