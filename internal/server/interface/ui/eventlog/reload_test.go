package eventlog

import (
	"testing"

	"github.com/google/uuid"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/tagstate"
)

func TestReloadTargetsFor(t *testing.T) {
	sceneID := uuid.MustParse("00000000-0000-0000-0000-000000000003")
	tests := []struct {
		ev   apiv0.Event
		want ReloadTargets
	}{
		{apiv0.Event{Type: apiv0.EventWidgetTypeCreated}, ReloadTargets{WidgetTypes: true}},
		{apiv0.Event{Type: apiv0.EventWidgetTypeUpdated}, ReloadTargets{WidgetTypes: true}},
		{apiv0.Event{Type: apiv0.EventWidgetTypeDeleted}, ReloadTargets{WidgetTypes: true}},
		{apiv0.Event{Type: apiv0.EventLibraryUpdated}, ReloadTargets{WidgetTypes: true, Libraries: true}},
		{apiv0.Event{Type: apiv0.EventLibraryImportUpdated}, ReloadTargets{LibraryImports: true, Libraries: true}},
		{apiv0.Event{Type: apiv0.EventSceneCreated}, ReloadTargets{Scenes: true}},
		{apiv0.Event{Type: apiv0.EventSceneUpdated}, ReloadTargets{Scenes: true}},
		{apiv0.Event{Type: apiv0.EventSceneDeleted}, ReloadTargets{Scenes: true}},
		{apiv0.Event{Type: apiv0.EventWidgetCreated, SceneID: sceneID.String()}, ReloadTargets{Scene: sceneID}},
		{apiv0.Event{Type: apiv0.EventWidgetUpdated, SceneID: sceneID.String()}, ReloadTargets{Scene: sceneID}},
		{apiv0.Event{Type: apiv0.EventWidgetDeleted, SceneID: sceneID.String()}, ReloadTargets{Scene: sceneID}},
		// Without its Scene (an older server) or with one that does not parse.
		{apiv0.Event{Type: apiv0.EventWidgetUpdated}, ReloadTargets{Scenes: true, Widgets: true}},
		{apiv0.Event{Type: apiv0.EventWidgetDeleted, SceneID: "not-a-uuid"}, ReloadTargets{Scenes: true, Widgets: true}},
		{apiv0.Event{Type: apiv0.EventTagCreated}, ReloadTargets{Tags: true}},
		{apiv0.Event{Type: apiv0.EventTagUpdated, Tag: &apiv0.TagResponse{ID: sceneID}}, ReloadTargets{}},
		{apiv0.Event{Type: apiv0.EventTagUpdated}, ReloadTargets{Tags: true}},
		{apiv0.Event{Type: apiv0.EventTagDeleted}, ReloadTargets{Tags: true}},
		{apiv0.Event{Type: apiv0.EventTagDefinitionUpdated}, ReloadTargets{Tags: true}},
		{apiv0.Event{Type: EventResync}, ReloadTargets{Projects: true, Libraries: true, WidgetTypes: true, SavedStates: true, Labels: true}},
		{apiv0.Event{Type: EventProjectResync}, ReloadTargets{LibraryImports: true, Scenes: true, Widgets: true, Tags: true, Devices: true, Environments: true, EnvironmentPairs: true, Deploy: true, SavedStates: true}},
		{apiv0.Event{Type: apiv0.EventProjectCreated}, ReloadTargets{Projects: true, Deploy: true}},
		{apiv0.Event{Type: apiv0.EventProjectUpdated}, ReloadTargets{Projects: true, Deploy: true}},
		{apiv0.Event{Type: apiv0.EventProjectDeleted}, ReloadTargets{Projects: true, Deploy: true}},
		// A Device is the choice of a Tag's supplier (task 102) and the name of
		// a pair on the Environments page (task 66_3). An Environment rereads
		// the list, a pair the pairs of its Environment — or all of them when
		// the event names none —, and the Deployment it runs changes on
		// deployment_created alone (task 72_4).
		{apiv0.Event{Type: apiv0.EventDeviceCreated}, ReloadTargets{Devices: true}},
		{apiv0.Event{Type: apiv0.EventEnvironmentUpdated}, ReloadTargets{Environments: true}},
		{apiv0.Event{Type: apiv0.EventEnvironmentDeviceDeleted, EnvironmentID: sceneID.String()}, ReloadTargets{Environment: sceneID}},
		{apiv0.Event{Type: apiv0.EventEnvironmentDeviceUpdated}, ReloadTargets{EnvironmentPairs: true}},
		{apiv0.Event{Type: apiv0.EventEnvironmentDeviceCreated, EnvironmentID: "not-a-uuid"}, ReloadTargets{EnvironmentPairs: true}},
		{apiv0.Event{Type: apiv0.EventDeploymentCreated}, ReloadTargets{Deploy: true}},
		{apiv0.Event{Type: apiv0.EventSavedStateCreated}, ReloadTargets{SavedStates: true}},
		{apiv0.Event{Type: apiv0.EventSavedStateTitleUpdated}, ReloadTargets{SavedStates: true}},
		// A label change reaches the history's chips and the label's count, not
		// a Draft (task 85_2, task 85_3).
		{apiv0.Event{Type: apiv0.EventLabelCreated}, ReloadTargets{Labels: true}},
		{apiv0.Event{Type: apiv0.EventLabelUpdated}, ReloadTargets{Labels: true}},
		{apiv0.Event{Type: apiv0.EventLabelDeleted}, ReloadTargets{Labels: true}},
		{apiv0.Event{Type: apiv0.EventLabelAssigned}, ReloadTargets{Labels: true}},
		{apiv0.Event{Type: apiv0.EventLabelUnassigned}, ReloadTargets{Labels: true}},
		{apiv0.Event{Type: apiv0.EventClientConnected}, ReloadTargets{}},

		{apiv0.Event{Type: apiv0.EventSystemReady}, ReloadTargets{}},
		{apiv0.Event{Type: "unknown"}, ReloadTargets{}},
		{apiv0.Event{}, ReloadTargets{}},
	}
	for _, tt := range tests {
		if got := ReloadTargetsFor(tt.ev); got != tt.want {
			t.Errorf("ReloadTargetsFor(%+v) = %+v, want %+v", tt.ev, got, tt.want)
		}
	}
}

// TestReloadTargetsFor_CoversEveryKnownEvent guards the table against a new
// aggregate event type added to the event log but not routed.
func TestReloadTargetsFor_CoversEveryKnownEvent(t *testing.T) {
	for eventType, info := range eventTypeInfoByType {
		if info.category == categoryClient || eventType == apiv0.EventSystemReady {
			continue // change no server-backed list
		}
		ev := apiv0.Event{Type: eventType}
		if eventType == apiv0.EventTagUpdated {
			// With the Tag's state the modes apply it instead of reloading;
			// without it, the Tags are reread.
			if got := ReloadTargetsFor(apiv0.Event{Type: eventType, Tag: &apiv0.TagResponse{}}); got != (ReloadTargets{}) {
				t.Errorf("%q with its Tag reloads %+v", eventType, got)
			}
		}
		if ReloadTargetsFor(ev) == (ReloadTargets{}) {
			t.Errorf("%q reloads nothing", eventType)
		}
	}
}

// TestReloadTargets_DraftChanged: the events that write a Draft's content ask
// for a reread of the stack (ADR 0017); a Tag's value and a Deploy change no
// Draft and leave the stack alone (task 72_4).
func TestReloadTargets_DraftChanged(t *testing.T) {
	changes := []apiv0.Event{
		{Type: apiv0.EventTagCreated},
		{Type: apiv0.EventTagDeleted},
		{Type: apiv0.EventSceneUpdated},
		{Type: apiv0.EventWidgetCreated},
		{Type: apiv0.EventLibraryImportDeleted},
		{Type: apiv0.EventWidgetTypeUpdated},
		{Type: apiv0.EventTagDefinitionUpdated},
		{Type: apiv0.EventDeviceCreated},
		{Type: apiv0.EventEnvironmentCreated},
		{Type: apiv0.EventEnvironmentDeviceDeleted, EnvironmentID: uuid.NewString()},
		{Type: EventResync},
	}
	for _, ev := range changes {
		if !ReloadTargetsFor(ev).DraftChanged() {
			t.Errorf("%q leaves the stack alone", ev.Type)
		}
	}
	unchanged := []apiv0.Event{
		{Type: apiv0.EventTagUpdated, Tag: &apiv0.TagResponse{}}, // a value, not a DraftChange
		{Type: apiv0.EventDeploymentCreated},                     // a Deploy takes a saved state (task 85_4)
		{Type: apiv0.EventClientConnected},
		{Type: apiv0.EventSystemReady},
	}
	for _, ev := range unchanged {
		if ReloadTargetsFor(ev).DraftChanged() {
			t.Errorf("%q rereads the stack", ev.Type)
		}
	}
}

func TestReloadTargets_WidgetsOf(t *testing.T) {
	selected, other := uuid.New(), uuid.New()

	for name, tc := range map[string]struct {
		targets  ReloadTargets
		selected uuid.UUID
		want     bool
	}{
		"every Scene's":      {ReloadTargets{Widgets: true}, selected, true},
		"the selected one's": {ReloadTargets{Scene: selected}, selected, true},
		"another Scene's":    {ReloadTargets{Scene: other}, selected, false},
		"none selected":      {ReloadTargets{}, uuid.Nil, false},
		"no Widgets":         {ReloadTargets{Scenes: true}, selected, false},
	} {
		if got := tc.targets.WidgetsOf(tc.selected); got != tc.want {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}

// TestReloadTargets_EnvironmentPairsOf: a pair event names its Environment, and
// one that names none makes the pairs of the Environment shown stale too
// (task 66_3).
func TestReloadTargets_EnvironmentPairsOf(t *testing.T) {
	selected, other := uuid.New(), uuid.New()

	for name, tc := range map[string]struct {
		targets  ReloadTargets
		selected uuid.UUID
		want     bool
	}{
		"every Environment's": {ReloadTargets{EnvironmentPairs: true}, selected, true},
		"the selected one's":  {ReloadTargets{Environment: selected}, selected, true},
		"another Environment": {ReloadTargets{Environment: other}, selected, false},
		"none selected":       {ReloadTargets{EnvironmentPairs: true}, uuid.Nil, true},
		"no pairs":            {ReloadTargets{Environments: true}, selected, false},
	} {
		if got := tc.targets.EnvironmentPairsOf(tc.selected); got != tc.want {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}

func TestApplyToTags(t *testing.T) {
	id := uuid.New()
	known := tagstate.Tags{}.Merge(0, []apiv0.TagResponse{{ID: id, Value: "1", Seq: 5}})
	value := func(ts tagstate.Tags) string { tag, _ := ts.Find(id); return tag.Value }

	updated := ApplyToTags(known, apiv0.Event{Type: apiv0.EventTagUpdated, ID: id.String(), Tag: &apiv0.TagResponse{ID: id, Value: "2", Seq: 6}})
	if value(updated) != "2" {
		t.Errorf("tag_updated: got %q, want its state", value(updated))
	}
	if got := ApplyToTags(known, apiv0.Event{Type: apiv0.EventTagUpdated, ID: id.String()}); value(got) != "1" {
		t.Errorf("tag_updated without a state: got %q, want the Tags as they were", value(got))
	}
	forgot := ApplyToTags(updated, apiv0.Event{Type: EventProjectResync})
	if got := ApplyToTags(forgot, apiv0.Event{Type: apiv0.EventTagUpdated, ID: id.String(), Tag: &apiv0.TagResponse{ID: id, Value: "fresh", Seq: 1}}); value(got) != "fresh" {
		t.Errorf("after a resync of the project's stream: got %q, want a state of the started-over seqs", value(got))
	}
	// The server's stream carries no Tags: its resync leaves them as they are.
	if got := ApplyToTags(updated, apiv0.Event{Type: EventResync}); value(ApplyToTags(got, apiv0.Event{Type: apiv0.EventTagUpdated, ID: id.String(), Tag: &apiv0.TagResponse{ID: id, Value: "old", Seq: 1}})) != "2" {
		t.Errorf("after a resync of the server's stream the seqs must be kept")
	}
	if got := ApplyToTags(known, apiv0.Event{Type: apiv0.EventSceneCreated}); value(got) != "1" {
		t.Errorf("another event: got %q", value(got))
	}
}
