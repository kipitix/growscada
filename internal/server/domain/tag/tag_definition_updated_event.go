package tag

import (
	"github.com/kipitix/growscada/internal/server/domain/event"
	"github.com/kipitix/growscada/internal/server/domain/id"
	"github.com/kipitix/growscada/internal/server/domain/project"
)

// TagDefinitionUpdatedEvent is recorded by Tag.Update: a change of the Tag's
// definition — its name, description, TagType or supplier. It is apart from
// tag_updated, which names a write of the Tag's state by its supplier
// (ADR 0011, task 102).
type TagDefinitionUpdatedEvent interface {
	TagEvent
}

type tagDefinitionUpdatedEventImpl struct {
	tagEventImpl
}

var _ TagDefinitionUpdatedEvent = (*tagDefinitionUpdatedEventImpl)(nil)

func NewTagDefinitionUpdatedEvent(anID id.ID[Tag], aProjectID id.ID[project.Project], opts ...event.EventOption) TagDefinitionUpdatedEvent {
	return &tagDefinitionUpdatedEventImpl{
		tagEventImpl: tagEventImpl{
			Base:    event.NewBase(event.EventTypeTagDefinitionUpdated, opts...),
			tagID:   anID,
			Content: project.NewContent(aProjectID),
		},
	}
}
