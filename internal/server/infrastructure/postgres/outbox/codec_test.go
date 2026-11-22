package outbox_test

import (
	"testing"
	"time"

	"github.com/kipitix/growscada/internal/server/domain/device"
	"github.com/kipitix/growscada/internal/server/domain/draft"
	"github.com/kipitix/growscada/internal/server/domain/event"
	"github.com/kipitix/growscada/internal/server/domain/id"
	"github.com/kipitix/growscada/internal/server/domain/label"
	"github.com/kipitix/growscada/internal/server/domain/library"
	"github.com/kipitix/growscada/internal/server/domain/libraryimport"
	"github.com/kipitix/growscada/internal/server/domain/project"
	"github.com/kipitix/growscada/internal/server/domain/scene"
	"github.com/kipitix/growscada/internal/server/domain/tag"
	"github.com/kipitix/growscada/internal/server/domain/tagstate"
	"github.com/kipitix/growscada/internal/server/domain/version"
	"github.com/kipitix/growscada/internal/server/infrastructure/postgres/outbox"
)

// unstoredEventTypes are the event types the outbox never holds: those of
// delivery, tag_updated, which the Runtime node publishes itself, and
// deployment_created, which it publishes once a Deploy has committed (ADR 0011,
// task 35).
var unstoredEventTypes = map[event.EventType]bool{
	event.EventTypeSystemReady:        true,
	event.EventTypeClientConnected:    true,
	event.EventTypeClientDisconnected: true,
	event.EventTypeTagUpdated:         true,
	event.EventTypeDeploymentCreated:  true,
}

// sampleEvents returns one event of every domain event type.
func sampleEvents(t *testing.T) []event.Event {
	t.Helper()
	ts := event.WithTimestamp(event.NewEventTimestamp(
		event.EventTimestampWithTime(time.Date(2026, 10, 6, 12, 30, 15, 123456789, time.UTC))))

	projectID := id.NewID[project.Project]()
	tagID := id.NewID[tag.Tag]()
	wtID := id.NewID[library.WidgetType]()
	sceneID := id.NewID[scene.Scene]()
	widgetID := id.NewID[scene.Widget]()
	libraryID := id.NewID[library.Library]()
	deviceID := id.NewID[device.Device]()
	environmentID := id.NewID[device.Environment]()
	labelID := id.NewID[label.Label]()
	return []event.Event{
		tag.NewTagCreatedEvent(tagID, projectID, ts),
		tag.NewTagDefinitionUpdatedEvent(tagID, projectID, ts),
		tag.NewTagDeletedEvent(tagID, projectID, ts),
		library.NewWidgetTypeCreatedEvent(wtID, libraryID, ts),
		library.NewWidgetTypeUpdatedEvent(wtID, libraryID, ts),
		library.NewWidgetTypeDeletedEvent(wtID, libraryID, ts),
		library.NewLibraryCreatedEvent(libraryID, ts),
		library.NewLibraryUpdatedEvent(libraryID, ts),
		library.NewLibraryDeletedEvent(libraryID, ts),
		libraryimport.NewLibraryImportCreatedEvent(libraryID, projectID, ts),
		libraryimport.NewLibraryImportUpdatedEvent(libraryID, projectID, ts),
		libraryimport.NewLibraryImportDeletedEvent(libraryID, projectID, ts),
		scene.NewSceneCreatedEvent(sceneID, projectID, ts),
		scene.NewSceneUpdatedEvent(sceneID, projectID, ts),
		scene.NewSceneDeletedEvent(sceneID, projectID, ts),
		scene.NewWidgetCreatedEvent(widgetID, sceneID, projectID, wtID, ts),
		scene.NewWidgetUpdatedEvent(widgetID, sceneID, projectID, wtID, ts),
		scene.NewWidgetUpdatedByReconciliationEvent(widgetID, sceneID, projectID, wtID, ts),
		scene.NewWidgetDeletedEvent(widgetID, sceneID, projectID, ts),
		project.NewProjectCreatedEvent(projectID, ts),
		project.NewProjectUpdatedEvent(projectID, ts),
		project.NewProjectDeletedEvent(projectID, ts),
		device.NewDeviceCreatedEvent(deviceID, projectID, ts),
		device.NewDeviceUpdatedEvent(deviceID, projectID, ts),
		device.NewDeviceDeletedEvent(deviceID, projectID, ts),
		device.NewEnvironmentCreatedEvent(environmentID, projectID, ts),
		device.NewEnvironmentUpdatedEvent(environmentID, projectID, ts),
		device.NewEnvironmentDeletedEvent(environmentID, projectID, ts),
		device.NewEnvironmentDeviceCreatedEvent(environmentID, deviceID, projectID, ts),
		draft.NewSavedStateCreatedEvent(draft.ProjectScope(projectID), 2, ts),
		draft.NewSavedStateTitleUpdatedEvent(draft.LibraryScope(libraryID), 3, ts),
		device.NewEnvironmentDeviceUpdatedEvent(environmentID, deviceID, projectID, ts),
		device.NewEnvironmentDeviceDeletedEvent(environmentID, deviceID, projectID, ts),
		label.NewLabelCreatedEvent(labelID, ts),
		label.NewLabelUpdatedEvent(labelID, ts),
		label.NewLabelDeletedEvent(labelID, ts),
		label.NewLabelAssignedEvent(labelID, draft.ProjectScope(projectID), 5, ts),
		label.NewLabelUnassignedEvent(labelID, draft.LibraryScope(libraryID), 6, ts),
	}
}

func TestCodec_SamplesCoverEveryDomainEventType(t *testing.T) {
	covered := map[event.EventType]bool{}
	for _, e := range sampleEvents(t) {
		covered[e.Type()] = true
	}
	for _, et := range event.AllEventTypes() {
		if !unstoredEventTypes[et] && !covered[et] {
			t.Errorf("no sample of %s: add one, and teach the codec to store it", et)
		}
	}
}

func TestCodec_EveryEventSurvivesRoundTrip(t *testing.T) {
	for _, original := range sampleEvents(t) {
		t.Run(original.Type().String(), func(t *testing.T) {
			data, err := outbox.Encode(original)
			if err != nil {
				t.Fatalf("Encode: %v", err)
			}
			decoded, err := outbox.Decode(original.Type(), data)
			if err != nil {
				t.Fatalf("Decode: %v", err)
			}

			if decoded.Type() != original.Type() {
				t.Errorf("type %s, want %s", decoded.Type(), original.Type())
			}
			if !decoded.Timestamp().Time().Equal(original.Timestamp().Time()) {
				t.Errorf("timestamp %s, want %s", decoded.Timestamp(), original.Timestamp())
			}
			assertSameSubject(t, original, decoded)
		})
	}
}

func assertSameSubject(t *testing.T, original, decoded event.Event) {
	t.Helper()
	if want, ok := original.(project.ContentEvent); ok {
		got, ok := decoded.(project.ContentEvent)
		if !ok || got.ProjectID() != want.ProjectID() {
			t.Errorf("decoded %T, want project %s", decoded, want.ProjectID())
		}
	}
	switch want := original.(type) {
	case project.ProjectEvent:
		if _, ok := decoded.(project.ProjectEvent); !ok {
			t.Errorf("decoded %T, want a project.ProjectEvent", decoded)
		}
	case tag.TagEvent:
		if got := decoded.(tag.TagEvent); got.TagID() != want.TagID() {
			t.Errorf("tag ID %s, want %s", got.TagID(), want.TagID())
		}
	case library.WidgetTypeEvent:
		if got := decoded.(library.WidgetTypeEvent); got.WidgetTypeID() != want.WidgetTypeID() || got.LibraryID() != want.LibraryID() {
			t.Errorf("widget type %s of %s, want %s of %s", got.WidgetTypeID(), got.LibraryID(), want.WidgetTypeID(), want.LibraryID())
		}
	case library.LibraryEvent:
		got, ok := decoded.(library.LibraryEvent)
		if !ok || got.LibraryID() != want.LibraryID() {
			t.Errorf("decoded %T, want an event of library %s", decoded, want.LibraryID())
		}
	case libraryimport.LibraryImportEvent:
		if got, ok := decoded.(libraryimport.LibraryImportEvent); !ok || got.LibraryID() != want.LibraryID() {
			t.Errorf("decoded %T, want a pin of library %s", decoded, want.LibraryID())
		}
	case scene.WidgetEvent:
		got := decoded.(scene.WidgetEvent)
		if got.WidgetID() != want.WidgetID() || got.SceneID() != want.SceneID() {
			t.Errorf("widget %s in scene %s, want %s in %s", got.WidgetID(), got.SceneID(), want.WidgetID(), want.SceneID())
		}
		if typedWant, ok := want.(scene.WidgetTypedEvent); ok {
			gotTyped, ok := decoded.(scene.WidgetTypedEvent)
			if !ok || gotTyped.TypeID() != typedWant.TypeID() {
				t.Errorf("decoded %T, want widget type %s", decoded, typedWant.TypeID())
			}
		}
		if updatedWant, ok := want.(scene.WidgetUpdatedEvent); ok {
			if got := decoded.(scene.WidgetUpdatedEvent).ByReconciliation(); got != updatedWant.ByReconciliation() {
				t.Errorf("by reconciliation %t, want %t", got, updatedWant.ByReconciliation())
			}
		}
	case device.EnvironmentDeviceEvent:
		got, ok := decoded.(device.EnvironmentDeviceEvent)
		if !ok || got.EnvironmentID() != want.EnvironmentID() || got.DeviceID() != want.DeviceID() {
			t.Errorf("decoded %T, want the pair (%s, %s)", decoded, want.EnvironmentID(), want.DeviceID())
		}
	case device.DeviceEvent:
		if got, ok := decoded.(device.DeviceEvent); !ok || got.DeviceID() != want.DeviceID() {
			t.Errorf("decoded %T, want an event of device %s", decoded, want.DeviceID())
		}
	case device.EnvironmentEvent:
		if got, ok := decoded.(device.EnvironmentEvent); !ok || got.EnvironmentID() != want.EnvironmentID() {
			t.Errorf("decoded %T, want an event of environment %s", decoded, want.EnvironmentID())
		}
	case draft.SavedStateEvent:
		got, ok := decoded.(draft.SavedStateEvent)
		if !ok || got.Scope().String() != want.Scope().String() || got.SavedStateNumber() != want.SavedStateNumber() {
			t.Errorf("decoded %T, want saved state %d of %s", decoded, want.SavedStateNumber(), want.Scope())
		}
	case scene.SceneEvent:
		if got := decoded.(scene.SceneEvent); got.SceneID() != want.SceneID() {
			t.Errorf("scene ID %s, want %s", got.SceneID(), want.SceneID())
		}
	case label.LabelAssignmentEvent:
		got, ok := decoded.(label.LabelAssignmentEvent)
		if !ok || got.LabelID() != want.LabelID() || got.Scope() != want.Scope() || got.SavedStateNumber() != want.SavedStateNumber() {
			t.Errorf("decoded %T, want saved state %d of %s of label %s", decoded, want.SavedStateNumber(), want.Scope(), want.LabelID())
		}
	case label.LabelEvent:
		if got, ok := decoded.(label.LabelEvent); !ok || got.LabelID() != want.LabelID() {
			t.Errorf("decoded %T, want an event of label %s", decoded, want.LabelID())
		}
	default:
		t.Fatalf("unexpected event %T", original)
	}
}

func TestCodec_UnstoredEventTypes_AreNotDecoded(t *testing.T) {
	for et := range unstoredEventTypes {
		if _, err := outbox.Decode(et, []byte(`{"id":"00000000-0000-0000-0000-000000000000"}`)); err == nil {
			t.Errorf("expected %s to be refused", et)
		}
	}
}

// TestCodec_TagUpdated_IsNotEncoded: a Tag state's write bypasses the outbox
// (ADR 0011), so its event never reaches Append.
func TestCodec_TagUpdated_IsNotEncoded(t *testing.T) {
	name, _ := tag.NewTagName("boiler.pressure")
	state, err := tagstate.Initial(tagstate.Definition{
		TagID: id.NewID[tag.Tag](), ProjectID: id.NewID[project.Project](), Name: name, Type: tag.TagTypeInteger, Version: version.Committed[tag.Tag](),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := outbox.Encode(tagstate.NewTagUpdatedEvent(state)); err == nil {
		t.Error("tag_updated was encoded for the outbox")
	}
}

// A row written before Widget events carried their WidgetType still decodes,
// into a Widget event that names no WidgetType: the policy keyed by it
// enqueues no job for it.
func TestCodec_WidgetEventWithoutWidgetType_Decodes(t *testing.T) {
	const row = `{"timestamp":"2026-10-06T12:30:15Z","id":"6f1c2a52-6e0c-4b8e-9d0a-3c1e5b7a9f10","scene_id":"0b7e7c1e-2f4d-4a6b-8c9d-1e2f3a4b5c6d",` +
		`"project_id":"b0000000-0000-4000-8000-000000000001"}`
	for _, et := range []event.EventType{event.EventTypeWidgetCreated, event.EventTypeWidgetUpdated} {
		t.Run(et.String(), func(t *testing.T) {
			decoded, err := outbox.Decode(et, []byte(row))
			if err != nil {
				t.Fatalf("Decode: %v", err)
			}
			widget, ok := decoded.(scene.WidgetEvent)
			if !ok || decoded.Type() != et {
				t.Fatalf("decoded %T of type %s, want a scene.WidgetEvent of type %s", decoded, decoded.Type(), et)
			}
			if widget.WidgetID().String() != "6f1c2a52-6e0c-4b8e-9d0a-3c1e5b7a9f10" || widget.SceneID().String() != "0b7e7c1e-2f4d-4a6b-8c9d-1e2f3a4b5c6d" {
				t.Errorf("widget %s in scene %s", widget.WidgetID(), widget.SceneID())
			}
			if typed, ok := decoded.(scene.WidgetTypedEvent); ok {
				t.Errorf("widget type %s, want none", typed.TypeID())
			}
		})
	}
}

// TestCodec_ContentEventWithoutProject_IsRefused: an event of a Project's
// content says which Project it describes (ADR 0006); the migration gave
// every waiting row one.
func TestCodec_ContentEventWithoutProject_IsRefused(t *testing.T) {
	const row = `{"timestamp":"2026-10-06T12:30:15Z","id":"6f1c2a52-6e0c-4b8e-9d0a-3c1e5b7a9f10","scene_id":"0b7e7c1e-2f4d-4a6b-8c9d-1e2f3a4b5c6d"}`
	for _, et := range []event.EventType{
		event.EventTypeTagCreated, event.EventTypeSceneCreated, event.EventTypeWidgetDeleted,
		event.EventTypeDeviceCreated, event.EventTypeEnvironmentUpdated, event.EventTypeEnvironmentDeviceCreated,
	} {
		if _, err := outbox.Decode(et, []byte(row)); err == nil {
			t.Errorf("%s without project_id: expected an error", et)
		}
	}
}

// A row written before a Commit was called a saved state carries the event's
// old name and the number under "commit" (task 88_2; ADR 0026): the row still
// decodes, with that number.
func TestCodec_SavedStateRowWrittenBeforeTheRename_Decodes(t *testing.T) {
	const row = `{"timestamp":"2026-11-15T12:30:15Z","id":"b0000000-0000-4000-8000-000000000001","project_id":"b0000000-0000-4000-8000-000000000002","commit":3}`
	eventType, err := event.NewEventType("commit_created")
	if err != nil {
		t.Fatalf("the stored event type of an old row: %v", err)
	}
	decoded, err := outbox.Decode(eventType, []byte(row))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	savedState, ok := decoded.(draft.SavedStateEvent)
	if !ok {
		t.Fatalf("decoded %T, want a draft.SavedStateEvent", decoded)
	}
	if savedState.SavedStateNumber() != 3 {
		t.Errorf("the saved state number is %d, want 3", savedState.SavedStateNumber())
	}
}
