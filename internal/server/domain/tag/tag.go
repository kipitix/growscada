package tag

import (
	"fmt"
	"slices"

	"github.com/kipitix/growscada/internal/server/domain/event"
	"github.com/kipitix/growscada/internal/server/domain/id"
	"github.com/kipitix/growscada/internal/server/domain/project"
)

// Tag - interface representing a Tag definition: the Tag's name, description,
// TagType and supplier, configuration of the Draft held by the Engineering node
// (ADR 0011). Its value and Quality are its Tag state, held by the Runtime node
// (tagstate.TagState). It belongs to exactly one Project, fixed at creation
// (ADR 0006).
// Entity of its Project's Draft (ADR 0016), which carries the one Version of
// the Draft's content: a Tag has no Version of its own, and every change of
// its definition is one Draft write (task 102).
type Tag interface {
	ID() id.ID[Tag]
	// ProjectID is the Project the tag belongs to; it never changes.
	ProjectID() id.ID[project.Project]
	Name() TagName
	// Description is the optional free text saying what the Tag is for; empty
	// when it has none.
	Description() TagDescription
	Type() TagType
	// Supplier is the Device that supplies the Tag's values, part of the Tag
	// definition; NoSupplier when people write the Tag. At most one Device
	// supplies a Tag.
	Supplier() Supplier

	// Update changes the definition — the name, the description, the TagType
	// and the supplier — and records a TagDefinitionUpdatedEvent. It validates
	// the TagType; uniqueness of the name within the Project and the supplier
	// being a Device of that Project are the repository's.
	// Returns an error if the type is the invalid zero value.
	Update(aName TagName, aDescription TagDescription, aType TagType, aSupplier Supplier) (Tag, error)

	// Delete returns the Tag with a TagDeletedEvent recorded; the Draft's
	// write removes it and unbinds it from the fail's Widgets.
	Delete() Tag

	event.Recorder
	fmt.Stringer
}

// tagImpl - tag implementation struct
type tagImpl struct {
	id          id.ID[Tag]
	projectID   id.ID[project.Project]
	name        TagName
	description TagDescription
	tagType     TagType
	supplier    Supplier
	pending     []event.Event
}

var _ Tag = (*tagImpl)(nil)

// CreateTag creates a new, not yet saved tag of the Project aProjectID,
// described by aDescription, supplied by the Device of aSupplier (NoSupplier
// when people write it), and records a TagCreatedEvent. Its state, until its
// supplier writes one, is its TagType's zero value with Quality Bad
// (tagstate.Initial).
// Returns an error if the type is the invalid zero value.
func CreateTag(anID id.ID[Tag], aProjectID id.ID[project.Project], aName TagName, aDescription TagDescription, aType TagType, aSupplier Supplier) (Tag, error) {
	t, err := ReconstituteTag(anID, aProjectID, aName, aDescription, aType, aSupplier)
	if err != nil {
		return nil, err
	}
	impl := t.(*tagImpl)
	impl.pending = []event.Event{NewTagCreatedEvent(anID, aProjectID)}
	return impl, nil
}

// ReconstituteTag rebuilds a tag as stored; it records no event. For
// repositories. aSupplier is the Tag's supplier, NoSupplier
// when people write it.
// Returns an error if the type is the invalid zero value.
func ReconstituteTag(anID id.ID[Tag], aProjectID id.ID[project.Project], aName TagName, aDescription TagDescription, aType TagType, aSupplier Supplier) (Tag, error) {
	if !aType.IsValid() {
		return nil, fmt.Errorf("cannot create tag: invalid type")
	}
	return &tagImpl{
		id:          anID,
		projectID:   aProjectID,
		name:        aName,
		description: aDescription,
		tagType:     aType,
		supplier:    aSupplier,
	}, nil
}

func (t tagImpl) ID() id.ID[Tag]                    { return t.id }
func (t tagImpl) ProjectID() id.ID[project.Project] { return t.projectID }
func (t tagImpl) Name() TagName                     { return t.name }
func (t tagImpl) Description() TagDescription       { return t.description }
func (t tagImpl) Type() TagType                     { return t.tagType }
func (t tagImpl) Supplier() Supplier                { return t.supplier }

func (t *tagImpl) Update(aName TagName, aDescription TagDescription, aType TagType, aSupplier Supplier) (Tag, error) {
	if !aType.IsValid() {
		return nil, fmt.Errorf("cannot update tag: invalid type")
	}
	updated := *t
	updated.name = aName
	updated.description = aDescription
	updated.tagType = aType
	updated.supplier = aSupplier
	updated.pending = append(slices.Clone(t.pending), NewTagDefinitionUpdatedEvent(t.id, t.projectID))
	return &updated, nil
}

func (t *tagImpl) Delete() Tag {
	deleted := *t
	deleted.pending = append(slices.Clone(t.pending), NewTagDeletedEvent(t.id, t.projectID))
	return &deleted
}

func (t tagImpl) PendingEvents() []event.Event {
	return slices.Clone(t.pending)
}

// String returns a string representation of the tag.
func (t tagImpl) String() string {
	return fmt.Sprintf("Tag: %s, Type: %s", t.name, t.tagType)
}
