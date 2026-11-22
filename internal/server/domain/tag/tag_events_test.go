package tag

import (
	"testing"
	"time"

	"github.com/kipitix/growscada/internal/server/domain/event"
	"github.com/kipitix/growscada/internal/server/domain/id"
)

func makeCreatedTag(t *testing.T) Tag {
	t.Helper()
	name, _ := NewTagName("pressure")
	aTag, err := CreateTag(id.NewID[Tag](), testProject, name, NoTagDescription(), TagTypeInteger, NoSupplier())
	if err != nil {
		t.Fatalf("CreateTag: %v", err)
	}
	return aTag
}

func TestCreateTag_RecordsCreatedEvent(t *testing.T) {
	aTag := makeCreatedTag(t)

	events := aTag.PendingEvents()
	if len(events) != 1 {
		t.Fatalf("expected 1 pending event, got %d", len(events))
	}
	created, ok := events[0].(TagCreatedEvent)
	if !ok {
		t.Fatalf("expected TagCreatedEvent, got %T", events[0])
	}
	if created.Type() != event.EventTypeTagCreated || created.TagID() != aTag.ID() {
		t.Errorf("unexpected event %s for tag %s", created, created.TagID())
	}
}

func TestReconstituteTag_RecordsNothing(t *testing.T) {
	if got := makeTestTag(t).PendingEvents(); len(got) != 0 {
		t.Errorf("expected no pending events, got %v", got)
	}
}

func TestTag_Delete_RecordsDeletedEvent(t *testing.T) {
	aTag := makeTestTag(t)
	deletedTag := aTag.Delete()

	events := deletedTag.PendingEvents()
	if len(events) != 1 {
		t.Fatalf("expected 1 pending event, got %d", len(events))
	}
	deleted, ok := events[0].(TagDeletedEvent)
	if !ok || deleted.TagID() != aTag.ID() {
		t.Errorf("expected TagDeletedEvent for %s, got %v", aTag.ID(), events[0])
	}
	if got := aTag.PendingEvents(); len(got) != 0 {
		t.Errorf("Delete changed the tag it was called on: %v", got)
	}
}

func TestTag_PendingEvents_ReturnsCopy(t *testing.T) {
	aTag := makeCreatedTag(t)
	events := aTag.PendingEvents()
	events[0] = nil
	if aTag.PendingEvents()[0] == nil {
		t.Error("changing the returned slice changed the tag")
	}
}

func TestNewTagCreatedEvent_WithTimestamp_SetsTimestamp(t *testing.T) {
	fixed := event.NewEventTimestamp(event.EventTimestampWithTime(time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)))
	e := NewTagCreatedEvent(id.NewID[Tag](), testProject, event.WithTimestamp(fixed))

	if !e.Timestamp().Time().Equal(fixed.Time()) {
		t.Errorf("expected %v, got %v", fixed.Time(), e.Timestamp().Time())
	}
}

func TestNewTagDeletedEvent_TypeAndID(t *testing.T) {
	tagID := id.NewID[Tag]()
	e := NewTagDeletedEvent(tagID, testProject)
	if e.Type() != event.EventTypeTagDeleted || e.TagID() != tagID {
		t.Errorf("unexpected event %s for tag %s", e, e.TagID())
	}
	if e.Timestamp().Time().IsZero() {
		t.Error("expected non-zero timestamp")
	}
}

// TestTagEvents_NameTheTagsProject checks that every event a Tag records names
// its Project (ADR 0006): created and deleted.
func TestTagEvents_NameTheTagsProject(t *testing.T) {
	aTag := makeCreatedTag(t)
	if aTag.ProjectID() != testProject {
		t.Fatalf("ProjectID = %s, want %s", aTag.ProjectID(), testProject)
	}
	events := aTag.Delete().PendingEvents()
	if len(events) != 2 {
		t.Fatalf("expected 2 pending events, got %d", len(events))
	}
	for _, e := range events {
		tagEvent, ok := e.(TagEvent)
		if !ok || tagEvent.ProjectID() != testProject {
			t.Errorf("%s does not name the tag's project %s", e.Type(), testProject)
		}
	}
}

func TestTag_Update_RecordsDefinitionUpdatedEvent(t *testing.T) {
	aTag := makeCreatedTag(t)
	name, _ := NewTagName("pressure-2")
	description, _ := NewTagDescription("what it measures")
	updated, err := aTag.Update(name, description, TagTypeString, NoSupplier())
	if err != nil {
		t.Fatalf("Update: %v", err)
	}

	var definitions []event.Event
	for _, e := range updated.PendingEvents() {
		if e.Type() == event.EventTypeTagDefinitionUpdated {
			definitions = append(definitions, e)
		}
	}
	if len(definitions) != 1 {
		t.Fatalf("expected 1 tag_definition_updated, got %d", len(definitions))
	}
	definition := definitions[0].(TagDefinitionUpdatedEvent)
	if definition.TagID() != aTag.ID() {
		t.Errorf("unexpected event %s for tag %s", definition, definition.TagID())
	}
}
