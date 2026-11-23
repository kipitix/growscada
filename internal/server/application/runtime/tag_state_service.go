// Package runtime holds the use-case services of the Runtime node
// (ADR 0011): the Tag states, the Deployments a Deploy creates, the Device
// Tokens and the configuration of the Device Gateways. It never imports the
// Engineering node's packages, nor do they import it: the Engineering node
// reaches it through its RuntimeNode port, which the server wires to these
// services in-process.
package runtime

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kipitix/growscada/internal/server/domain/device"
	"github.com/kipitix/growscada/internal/server/domain/event"
	"github.com/kipitix/growscada/internal/server/domain/id"
	"github.com/kipitix/growscada/internal/server/domain/organization"
	"github.com/kipitix/growscada/internal/server/domain/project"
	"github.com/kipitix/growscada/internal/server/domain/tag"
	"github.com/kipitix/growscada/internal/server/domain/tagstate"
)

// ErrInvalidInput matches (errors.Is) an error caused by the caller's input
// to the Runtime node, as application.ErrInvalidInput does for the
// Engineering node's.
var ErrInvalidInput = errors.New("invalid input")

// InvalidInputError marks an error as invalid input and names its request
// field. Field is empty when the error has no single field.
type InvalidInputError struct {
	Field string
	err   error
}

func (e InvalidInputError) Error() string {
	if e.Field != "" {
		prefix := e.Field + ": "
		if strings.HasPrefix(e.err.Error(), prefix) {
			return strings.TrimPrefix(e.err.Error(), prefix)
		}
	}
	return e.err.Error()
}
func (e InvalidInputError) Unwrap() error        { return e.err }
func (e InvalidInputError) Is(target error) bool { return target == ErrInvalidInput }

func invalidInput(err error) error {
	return InvalidInputError{err: err}
}

func invalidInputField(field string, err error) error {
	return InvalidInputError{Field: field, err: err}
}

// TagState is a Tag's state with its definition's copy. Seq 0: written by no
// supplier yet. WrittenAt is when the state was last written, changed or not;
// nil for a state nobody has written yet.
type TagState struct {
	ID          uuid.UUID
	Name        string
	Description string
	Type        string
	// SupplierDeviceID is the Device that supplies the Tag; nil when people
	// write it.
	SupplierDeviceID *uuid.UUID
	Version          int
	Value            string
	Quality          string
	Seq              int64
	WrittenAt        *time.Time
}

// SetTagValueInput is a write of a Tag's state; it states no expected
// Version: the latest write wins. DeviceID is the writer's Device — the
// supplier the write is checked against — the zero UUID when a person writes.
type SetTagValueInput struct {
	TagID    uuid.UUID
	Value    string
	Quality  string
	DeviceID uuid.UUID
}

// TagStateService is the Runtime node's service of Tag states. Every method
// takes the Project first.
type TagStateService interface {
	// SetTagValue writes a Tag's state and, once it is stored, publishes
	// tag_updated with it (at-most-once) — only when the value or the Quality
	// changed: a repeat keeps the previous seq, moves written_at and publishes
	// nothing (ADR 0019). The writer is the supplier the write is checked
	// against in the same query: a Tag a Device supplies is written by that
	// Device alone (tag.ErrTagNotSuppliedByDevice otherwise). A Project that is
	// not live, or of another Organization, is an error wrapping
	// project.ErrProjectNotFound; a Tag without a state one wrapping
	// tag.ErrTagNotFound.
	SetTagValue(ctx context.Context, projectID uuid.UUID, input SetTagValueInput) (TagState, error)
	// FindTagStates returns the states of the Tags with the given IDs; a Tag
	// without a state is left out.
	FindTagStates(ctx context.Context, projectID uuid.UUID, tagIDs []uuid.UUID) ([]TagState, error)
	// RemoveTagStates removes the states of the Tags; one without a state is
	// skipped.
	RemoveTagStates(ctx context.Context, projectID uuid.UUID, tagIDs []uuid.UUID) error
	// RemoveProjectTagStates removes the states of every Tag of the Project.
	RemoveProjectTagStates(ctx context.Context, projectID uuid.UUID) error
}

type tagStateServiceImpl struct {
	states       tagstate.Repository
	organization id.ID[organization.Organization]
	publish      func(event.Event)
}

var _ TagStateService = (*tagStateServiceImpl)(nil)

// NewTagStateService returns the service of the Tag states of the Projects
// of the Organization anOrganizationID; publish delivers tag_updated (the
// EventBus of the SSE streams).
func NewTagStateService(someStates tagstate.Repository, anOrganizationID id.ID[organization.Organization], publish func(event.Event)) TagStateService {
	return &tagStateServiceImpl{states: someStates, organization: anOrganizationID, publish: publish}
}

// SetTagValue is the hot path of Devices: the Quality is parsed before any
// query, the state is read with the check of its Project in one query, and
// the Project is read apart only when the Tag is not found, to tell a missing
// Project from a missing Tag.
func (s tagStateServiceImpl) SetTagValue(ctx context.Context, rawProjectID uuid.UUID, input SetTagValueInput) (TagState, error) {
	projectID := projectIDOf(rawProjectID)
	tagID := tagIDOf(input.TagID)
	quality, err := tag.NewTagQuality(input.Quality)
	if err != nil {
		return TagState{}, fmt.Errorf("cannot parse quality: %w", invalidInputField("quality", err))
	}

	current, err := s.states.FindInLiveProject(ctx, projectID, tagID, s.organization)
	if errors.Is(err, tag.ErrTagNotFound) {
		if projectErr := s.checkProject(ctx, projectID); projectErr != nil {
			return TagState{}, projectErr
		}
	}
	if err != nil {
		return TagState{}, fmt.Errorf("error on find tag state in repository: %w", err)
	}

	// The stored TagType is valid (the read rejects any other), so Write
	// fails only when the caller's value does not fit it.
	written, err := current.Write(input.Value, quality)
	if err != nil {
		return TagState{}, fmt.Errorf("cannot set tag value: %w", invalidInputField("value", err))
	}
	// Apart from the caller's cancellation: a write cancelled after its
	// UPDATE committed would store the state and publish no tag_updated.
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), writeTimeout)
	defer cancel()
	stored, changed, err := s.states.Write(writeCtx, written, supplierOf(input.DeviceID))
	if err != nil {
		return TagState{}, fmt.Errorf("cannot write tag state: %w", err)
	}
	if changed {
		s.publish(tagstate.NewTagUpdatedEvent(stored))
	}
	return NewTagState(stored), nil
}

// writeTimeout bounds a write of a state, run apart from the caller's
// cancellation.
const writeTimeout = 10 * time.Second

// checkProject returns an error wrapping project.ErrProjectNotFound unless
// the Project is live and of the server's Organization.
func (s tagStateServiceImpl) checkProject(ctx context.Context, projectID id.ID[project.Project]) error {
	live, err := s.states.IsProjectLive(ctx, projectID, s.organization)
	if err != nil {
		return err
	}
	if !live {
		return id.NotFound(project.ErrProjectNotFound, projectID)
	}
	return nil
}

func (s tagStateServiceImpl) FindTagStates(ctx context.Context, rawProjectID uuid.UUID, rawTagIDs []uuid.UUID) ([]TagState, error) {
	tagIDs := make([]id.ID[tag.Tag], len(rawTagIDs))
	for i, raw := range rawTagIDs {
		tagIDs[i] = tagIDOf(raw)
	}
	found, err := s.states.FindByIDs(ctx, projectIDOf(rawProjectID), tagIDs)
	if err != nil {
		return nil, fmt.Errorf("error on find tag states in repository: %w", err)
	}
	states := make([]TagState, 0, len(found))
	for _, tagID := range tagIDs {
		if st, ok := found[tagID]; ok {
			states = append(states, NewTagState(st))
		}
	}
	return states, nil
}

func (s tagStateServiceImpl) RemoveTagStates(ctx context.Context, rawProjectID uuid.UUID, rawTagIDs []uuid.UUID) error {
	tagIDs := make([]id.ID[tag.Tag], len(rawTagIDs))
	for i, raw := range rawTagIDs {
		tagIDs[i] = tagIDOf(raw)
	}
	if err := s.states.Delete(ctx, projectIDOf(rawProjectID), tagIDs); err != nil {
		return fmt.Errorf("cannot remove tag states: %w", err)
	}
	return nil
}

func (s tagStateServiceImpl) RemoveProjectTagStates(ctx context.Context, rawProjectID uuid.UUID) error {
	if err := s.states.DeleteAllOfProject(ctx, projectIDOf(rawProjectID)); err != nil {
		return fmt.Errorf("cannot remove tag states: %w", err)
	}
	return nil
}

// supplierOf is the Supplier of the writer: the zero Device UUID names no
// Device.
func supplierOf(rawDeviceID uuid.UUID) tag.Supplier {
	if rawDeviceID == uuid.Nil {
		return tag.NoSupplier()
	}
	return tag.SuppliedByDevice(id.NewID(id.IDWithUUID[device.Device](rawDeviceID)))
}

// NewTagState returns the DTO of a state; the interface layer translates
// tag_updated with it.
func NewTagState(s tagstate.TagState) TagState {
	def := s.Definition()
	state := TagState{
		ID:          def.TagID.UUID(),
		Name:        def.Name.String(),
		Description: def.Description.String(),
		Type:        def.Type.String(),
		Version:     def.Version.Number(),
		Value:       s.Value().String(),
		Quality:     s.Quality().String(),
		Seq:         int64(s.Seq()),
		WrittenAt:   s.WrittenAt(),
	}
	if supplier := def.Supplier; supplier.HasDevice() {
		deviceID := supplier.DeviceID().UUID()
		state.SupplierDeviceID = &deviceID
	}
	return state
}

func projectIDOf(raw uuid.UUID) id.ID[project.Project] {
	return id.NewID(id.IDWithUUID[project.Project](raw))
}

func tagIDOf(raw uuid.UUID) id.ID[tag.Tag] {
	return id.NewID(id.IDWithUUID[tag.Tag](raw))
}
