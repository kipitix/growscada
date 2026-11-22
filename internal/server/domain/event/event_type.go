package event

import "fmt"

// EventType - enumeration for event type.
// The zero value is invalid (see docs/adr/0001-no-unknown-enum-sentinels.md).
// Value Object
type EventType struct {
	eventType int
}

var _ fmt.Stringer = EventType{}

// Sentinel values for EventType. Must not be reassigned.
// The domain events are declared in the packages of their aggregates; the
// connection-lifecycle and system events belong to delivery (interface/
// eventbus). Their types are all listed here, so that every name a client
// may receive is defined once.
// A new value must also be added to eventTypeNames.
var (
	EventTypeSystemReady        = EventType{eventType: 1}
	EventTypeTagCreated         = EventType{eventType: 2}
	EventTypeTagUpdated         = EventType{eventType: 3}
	EventTypeTagDeleted         = EventType{eventType: 4}
	EventTypeWidgetTypeCreated  = EventType{eventType: 5}
	EventTypeWidgetTypeUpdated  = EventType{eventType: 6}
	EventTypeWidgetTypeDeleted  = EventType{eventType: 7}
	EventTypeWidgetCreated      = EventType{eventType: 8}
	EventTypeWidgetUpdated      = EventType{eventType: 9}
	EventTypeWidgetDeleted      = EventType{eventType: 10}
	EventTypeSceneCreated       = EventType{eventType: 11}
	EventTypeSceneUpdated       = EventType{eventType: 12}
	EventTypeSceneDeleted       = EventType{eventType: 13}
	EventTypeClientConnected    = EventType{eventType: 14}
	EventTypeClientDisconnected = EventType{eventType: 15}
	EventTypeProjectCreated     = EventType{eventType: 16}
	EventTypeProjectUpdated     = EventType{eventType: 17}
	EventTypeProjectDeleted     = EventType{eventType: 18}

	EventTypeLibraryCreated       = EventType{eventType: 19}
	EventTypeLibraryUpdated       = EventType{eventType: 20}
	EventTypeLibraryDeleted       = EventType{eventType: 21}
	EventTypeLibraryImportCreated = EventType{eventType: 24}
	EventTypeLibraryImportUpdated = EventType{eventType: 25}
	EventTypeLibraryImportDeleted = EventType{eventType: 26}

	EventTypeDeviceCreated            = EventType{eventType: 27}
	EventTypeDeviceUpdated            = EventType{eventType: 28}
	EventTypeDeviceDeleted            = EventType{eventType: 29}
	EventTypeEnvironmentCreated       = EventType{eventType: 30}
	EventTypeEnvironmentUpdated       = EventType{eventType: 31}
	EventTypeEnvironmentDeleted       = EventType{eventType: 32}
	EventTypeEnvironmentDeviceCreated = EventType{eventType: 33}
	EventTypeEnvironmentDeviceUpdated = EventType{eventType: 34}
	EventTypeEnvironmentDeviceDeleted = EventType{eventType: 35}

	EventTypeDeploymentCreated = EventType{eventType: 36}

	EventTypeSavedStateCreated      = EventType{eventType: 37}
	EventTypeSavedStateTitleUpdated = EventType{eventType: 38}

	// 23, 39, 40 and 41 were library_released, release_created,
	// release_note_updated and library_release_note_updated; they went with
	// Releases (task 85_7), and their numbers are not reused.

	EventTypeLabelCreated = EventType{eventType: 42}
	EventTypeLabelUpdated = EventType{eventType: 43}
	EventTypeLabelDeleted = EventType{eventType: 44}

	EventTypeLabelAssigned   = EventType{eventType: 45}
	EventTypeLabelUnassigned = EventType{eventType: 46}

	// EventTypeTagDefinitionUpdated is a change of a Tag definition — its
	// name, description, TagType or supplier (task 102). tag_updated stays
	// the write of the Tag's state (ADR 0011).
	EventTypeTagDefinitionUpdated = EventType{eventType: 47}
)

// eventTypeNames is the single source of truth for known event types:
// AllEventTypes, NewEventType and String are all derived from it.
// The order of entries is the order returned by AllEventTypes.
var eventTypeNames = []struct {
	eventType EventType
	name      string
}{
	{EventTypeSystemReady, "system_ready"},
	{EventTypeTagCreated, "tag_created"},
	{EventTypeTagUpdated, "tag_updated"},
	{EventTypeTagDeleted, "tag_deleted"},
	{EventTypeTagDefinitionUpdated, "tag_definition_updated"},
	{EventTypeWidgetTypeCreated, "widget_type_created"},
	{EventTypeWidgetTypeUpdated, "widget_type_updated"},
	{EventTypeWidgetTypeDeleted, "widget_type_deleted"},
	{EventTypeWidgetCreated, "widget_created"},
	{EventTypeWidgetUpdated, "widget_updated"},
	{EventTypeWidgetDeleted, "widget_deleted"},
	{EventTypeSceneCreated, "scene_created"},
	{EventTypeSceneUpdated, "scene_updated"},
	{EventTypeSceneDeleted, "scene_deleted"},
	{EventTypeClientConnected, "client_connected"},
	{EventTypeClientDisconnected, "client_disconnected"},
	{EventTypeProjectCreated, "project_created"},
	{EventTypeProjectUpdated, "project_updated"},
	{EventTypeProjectDeleted, "project_deleted"},
	{EventTypeLibraryCreated, "library_created"},
	{EventTypeLibraryUpdated, "library_updated"},
	{EventTypeLibraryDeleted, "library_deleted"},
	{EventTypeLibraryImportCreated, "library_import_created"},
	{EventTypeLibraryImportUpdated, "library_import_updated"},
	{EventTypeLibraryImportDeleted, "library_import_deleted"},
	{EventTypeDeviceCreated, "device_created"},
	{EventTypeDeviceUpdated, "device_updated"},
	{EventTypeDeviceDeleted, "device_deleted"},
	{EventTypeEnvironmentCreated, "environment_created"},
	{EventTypeEnvironmentUpdated, "environment_updated"},
	{EventTypeEnvironmentDeleted, "environment_deleted"},
	{EventTypeEnvironmentDeviceCreated, "environment_device_created"},
	{EventTypeEnvironmentDeviceUpdated, "environment_device_updated"},
	{EventTypeEnvironmentDeviceDeleted, "environment_device_deleted"},
	{EventTypeDeploymentCreated, "deployment_created"},
	{EventTypeSavedStateCreated, "saved_state_created"},
	{EventTypeSavedStateTitleUpdated, "saved_state_title_updated"},
	{EventTypeLabelCreated, "label_created"},
	{EventTypeLabelUpdated, "label_updated"},
	{EventTypeLabelDeleted, "label_deleted"},
	{EventTypeLabelAssigned, "label_assigned"},
	{EventTypeLabelUnassigned, "label_unassigned"},
}

// retiredEventTypeNames are the names a type had before it was renamed, so a
// row stored then still decodes (task 88_2; ADR 0026). They are read alone:
// nothing writes or publishes them, and String never answers one.
var retiredEventTypeNames = []struct {
	eventType EventType
	name      string
}{
	{EventTypeSavedStateCreated, "commit_created"},
	{EventTypeSavedStateTitleUpdated, "commit_title_updated"},
}

// AllEventTypes returns every known EventType.
func AllEventTypes() []EventType {
	types := make([]EventType, len(eventTypeNames))
	for i, entry := range eventTypeNames {
		types[i] = entry.eventType
	}
	return types
}

// NewEventType creates a new EventType from a string representation.
// Returns an error if the string does not match any known event type. A name
// a type had before a rename is read as the type it names now: a stored row
// written then still decodes, while nothing writes or publishes the old name.
func NewEventType(s string) (EventType, error) {
	for _, entry := range eventTypeNames {
		if entry.name == s {
			return entry.eventType, nil
		}
	}
	for _, entry := range retiredEventTypeNames {
		if entry.name == s {
			return entry.eventType, nil
		}
	}
	return EventType{}, fmt.Errorf("unknown event type: %q", s)
}

// IsValid reports whether the event type is one of the known values (not the zero value).
func (et EventType) IsValid() bool {
	return et != EventType{}
}

// String returns the string representation of the EventType.
// Implements the fmt.Stringer interface.
func (et EventType) String() string {
	for _, entry := range eventTypeNames {
		if entry.eventType == et {
			return entry.name
		}
	}
	return "invalid"
}
