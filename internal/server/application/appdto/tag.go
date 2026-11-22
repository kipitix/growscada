package appdto

import (
	"time"

	"github.com/google/uuid"
	"github.com/kipitix/growscada/internal/server/domain/tag"
)

// Tag is the application-layer DTO for tag data: its definition, from the
// Draft, with its state, from the Runtime node (ADR 0011). Fields have no
// JSON tags — serialization is handled at the interface layer.
type Tag struct {
	ID          uuid.UUID
	Name        string
	Description string
	Type        string
	// SupplierDeviceID is the Device that supplies the Tag's values; nil when
	// people write the Tag (task 102).
	SupplierDeviceID *uuid.UUID
	// Version is the Version of the Project's Draft, the same in every content
	// entity of one response (ADR 0016): a Tag is an entity of the Draft like
	// its Scene.
	Version int
	Value   string
	Quality string
	// Seq is the Journal position of the latest change of the state; 0 until
	// a supplier writes one.
	Seq int64
	// WrittenAt is when the state was last written, changed or not; nil until
	// a supplier writes one.
	WrittenAt *time.Time
}

// CreateTagInput holds the input data for creating a tag: its definition and
// the Version of the Draft the client saw. Its state starts as its TagType's
// zero value with Quality bad. A nil SupplierDeviceID means people write the
// Tag.
type CreateTagInput struct {
	Name             string
	Description      string
	Type             string
	SupplierDeviceID *uuid.UUID
	Version          int
}

// UpdateTagInput holds the input data for changing a tag's definition — its
// name, description, type and supplier — and the Version of the Draft the
// client saw (task 102). A nil SupplierDeviceID means people write the Tag.
type UpdateTagInput struct {
	Name             string
	Description      string
	Type             string
	SupplierDeviceID *uuid.UUID
	Version          int
}

// TagState is a Tag's state as the Runtime node holds it (RuntimeNode).
type TagState struct {
	ID        uuid.UUID
	Value     string
	Quality   string
	Seq       int64
	WrittenAt *time.Time
}

// InitialTagState returns the state of aTag before a supplier writes one
// (tag.TagType.InitialState).
func InitialTagState(aTag tag.Tag) TagState {
	state := TagState{ID: aTag.ID().UUID()}
	if value, quality, err := aTag.Type().InitialState(); err == nil {
		state.Value, state.Quality = value.String(), quality.String()
	}
	return state
}

// NewTag creates a Tag DTO from the tag.Tag domain aggregate and its state.
func NewTag(aTag tag.Tag, aState TagState, version int) Tag {
	dto := Tag{
		ID:          aTag.ID().UUID(),
		Name:        aTag.Name().String(),
		Description: aTag.Description().String(),
		Type:        aTag.Type().String(),
		Version:     version,
		Value:       aState.Value,
		Quality:     aState.Quality,
		Seq:         aState.Seq,
		WrittenAt:   aState.WrittenAt,
	}
	if supplier := aTag.Supplier(); supplier.HasDevice() {
		deviceID := supplier.DeviceID().UUID()
		dto.SupplierDeviceID = &deviceID
	}
	return dto
}
