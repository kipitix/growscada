package settings

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/kipitix/growscada/internal/server/domain/id"
	"github.com/kipitix/growscada/internal/server/domain/organization"
)

// ErrSettingsConflict is returned by Save when the settings were written by
// someone else since they were read: the stated Version is stale. A client
// rereads them and retries.
var ErrSettingsConflict = errors.New("user settings were changed concurrently")

// Repository keeps the per-user settings (task 81, ADR 0024). They are stored
// by their owner and Organization, apart from the aggregates they name; a
// write of them is one transaction over one row.
//
// The methods name the setting they keep — the library order, the project
// order, the order of one library's WidgetTypes — rather than hiding a key
// behind Find and Save: a second setting is a second pair of methods with its
// own row, never a key the caller has to know (ADR 0024).
type Repository interface {
	// FindLibraryOrder returns the library order of owner in org. ok is false
	// when the person never wrote one: the caller then works on Empty.
	FindLibraryOrder(ctx context.Context, owner id.ID[User], org id.ID[organization.Organization]) (Settings, bool, error)

	// SaveLibraryOrder writes the library order: one of the initial Version is
	// inserted at the first stored one, a stored one is replaced only while it
	// is still at the Version it was read at. A stale Version is
	// ErrSettingsConflict.
	SaveLibraryOrder(ctx context.Context, s Settings) (Settings, error)

	// FindProjectOrder returns the project order of owner in org (task 83).
	// ok is false when the person never wrote one.
	FindProjectOrder(ctx context.Context, owner id.ID[User], org id.ID[organization.Organization]) (Settings, bool, error)

	// SaveProjectOrder writes the project order, with the guarantees of
	// SaveLibraryOrder.
	SaveProjectOrder(ctx context.Context, s Settings) (Settings, error)

	// FindWidgetTypeOrder returns the order of the WidgetTypes of the library
	// libraryID that owner sees in org (task 99). ok is false when the person
	// never arranged that library: the key names the library, so every
	// library has its own row and its own Version.
	FindWidgetTypeOrder(ctx context.Context, owner id.ID[User], org id.ID[organization.Organization], libraryID uuid.UUID) (Settings, bool, error)

	// SaveWidgetTypeOrder writes the order of the WidgetTypes of the library
	// libraryID, with the guarantees of SaveLibraryOrder. A library deleted
	// elsewhere leaves its row behind, and that is harmless: the order is a
	// view, never an invariant (ADR 0024).
	SaveWidgetTypeOrder(ctx context.Context, s Settings, libraryID uuid.UUID) (Settings, error)

	// FindSceneOrder returns the order of the Scenes of the project projectID
	// that owner sees in org (task 101). ok is false when the person never
	// arranged that project: the key names the project, so every project has
	// its own row and its own Version.
	FindSceneOrder(ctx context.Context, owner id.ID[User], org id.ID[organization.Organization], projectID uuid.UUID) (Settings, bool, error)

	// SaveSceneOrder writes the order of the Scenes of the project projectID,
	// with the guarantees of SaveLibraryOrder. A project deleted elsewhere
	// leaves its row behind, and that is harmless: the order is a view, never
	// an invariant (ADR 0024).
	SaveSceneOrder(ctx context.Context, s Settings, projectID uuid.UUID) (Settings, error)

	// FindTagOrder returns the order of the Tags of the project projectID that
	// owner sees in org (task 102). ok is false when the person never arranged
	// that project: the key names the project, so every project has its own
	// row and its own Version.
	FindTagOrder(ctx context.Context, owner id.ID[User], org id.ID[organization.Organization], projectID uuid.UUID) (Settings, bool, error)

	// SaveTagOrder writes the order of the Tags of the project projectID, with
	// the guarantees of SaveLibraryOrder. A project deleted elsewhere leaves
	// its row behind, and that is harmless: the order is a view, never an
	// invariant (ADR 0024).
	SaveTagOrder(ctx context.Context, s Settings, projectID uuid.UUID) (Settings, error)
}
