package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/kipitix/growscada/internal/server/application"
	"github.com/kipitix/growscada/internal/server/domain/settings"
	"github.com/kipitix/growscada/internal/server/infrastructure/postgres/repositories"
)

// newSettingsService returns the service of the one person the server acts for
// in the sole Organization, over the real repository (task 99).
func newSettingsService(t *testing.T) application.SettingsService {
	t.Helper()
	if _, err := testDB.ExecContext(context.Background(), `DELETE FROM user_settings`); err != nil {
		t.Fatalf("clean the user settings: %v", err)
	}
	return application.NewSettingsService(
		repositories.NewUserSettingsRepositoryPostgres(testDB),
		settings.SingleUser(),
		soleOrganization(),
	)
}

// TestSettingsService_WidgetTypeOrder: the order of one library's WidgetTypes
// is read empty at Version 0, every write states the Version it read, a stale
// one is a conflict, repetitions and the zero ID are normalized away, and
// another library keeps an order of its own (task 99, ADR 0024).
func TestSettingsService_WidgetTypeOrder(t *testing.T) {
	ctx := context.Background()
	service := newSettingsService(t)

	library := uuid.MustParse("d0000000-0000-4000-8000-000000000001")
	otherLibrary := uuid.MustParse("d0000000-0000-4000-8000-000000000002")
	first := uuid.MustParse("a1b2c3d4-0001-4000-8000-000000000001")
	second := uuid.MustParse("a1b2c3d4-0002-4000-8000-000000000002")

	empty, err := service.WidgetTypeOrder(ctx, library)
	if err != nil {
		t.Fatalf("WidgetTypeOrder of a library never arranged: %v", err)
	}
	if empty.Version != 0 || len(empty.IDs) != 0 {
		t.Errorf("a library never arranged: version %d, ids %v; want 0 and none", empty.Version, empty.IDs)
	}

	// The first write states Version 0 and places two types; the repetition
	// and the zero ID are dropped.
	saved, err := service.SetWidgetTypeOrder(ctx, library, 0, []uuid.UUID{second, uuid.Nil, second, first})
	if err != nil {
		t.Fatalf("SetWidgetTypeOrder the first time: %v", err)
	}
	if saved.Version != 1 {
		t.Errorf("the first write stored version %d, want 1", saved.Version)
	}
	if len(saved.IDs) != 2 || saved.IDs[0] != second || saved.IDs[1] != first {
		t.Errorf("the stored order: %v, want [second, first]", saved.IDs)
	}

	// Other libraries are separate settings: one is still empty and the
	// library order of the same person is untouched.
	other, err := service.WidgetTypeOrder(ctx, otherLibrary)
	if err != nil {
		t.Fatalf("WidgetTypeOrder of another library: %v", err)
	}
	if other.Version != 0 || len(other.IDs) != 0 {
		t.Errorf("another library inherited the order: version %d, ids %v", other.Version, other.IDs)
	}
	libraryOrder, err := service.LibraryOrder(ctx)
	if err != nil {
		t.Fatalf("LibraryOrder: %v", err)
	}
	if libraryOrder.Version != 0 || len(libraryOrder.IDs) != 0 {
		t.Errorf("a WidgetType order became the library order: version %d, ids %v",
			libraryOrder.Version, libraryOrder.IDs)
	}

	// A write at the stale Version 0 is refused rather than overwriting the
	// order another tab stored.
	if _, err := service.SetWidgetTypeOrder(ctx, library, 0, []uuid.UUID{first}); !errors.Is(err, settings.ErrSettingsConflict) {
		t.Errorf("a stale write: %v, want ErrSettingsConflict", err)
	}

	updated, err := service.SetWidgetTypeOrder(ctx, library, saved.Version, []uuid.UUID{first})
	if err != nil {
		t.Fatalf("SetWidgetTypeOrder at the version read: %v", err)
	}
	if updated.Version != 2 {
		t.Errorf("the second write stored version %d, want 2", updated.Version)
	}
	if len(updated.IDs) != 1 || updated.IDs[0] != first {
		t.Errorf("the updated order: %v, want [first]", updated.IDs)
	}

	// An order of no type is [] — never null — at the next Version.
	cleared, err := service.SetWidgetTypeOrder(ctx, library, updated.Version, nil)
	if err != nil {
		t.Fatalf("SetWidgetTypeOrder an empty order: %v", err)
	}
	if cleared.Version != 3 {
		t.Errorf("the empty write stored version %d, want 3", cleared.Version)
	}
	if cleared.IDs == nil || len(cleared.IDs) != 0 {
		t.Errorf("an empty order: %v, want an empty slice", cleared.IDs)
	}

	// An ID of a type this library does not have is tolerated: the order is a
	// view of the list, and the client ignores what is gone (ADR 0024).
	gone := uuid.MustParse("a1b2c3d4-0009-4000-8000-000000000009")
	tolerated, err := service.SetWidgetTypeOrder(ctx, library, cleared.Version, []uuid.UUID{gone})
	if err != nil {
		t.Fatalf("SetWidgetTypeOrder with an ID the library lacks: %v", err)
	}
	if tolerated.Version != 4 {
		t.Errorf("the tolerated write stored version %d, want 4", tolerated.Version)
	}
	if len(tolerated.IDs) != 1 || tolerated.IDs[0] != gone {
		t.Errorf("the tolerated order: %v, want [gone]", tolerated.IDs)
	}
}

// TestSettingsService_SceneOrder: the order of one project's Scenes is read
// empty at Version 0, every write states the Version it read, a stale one is a
// conflict, repetitions and the zero ID are normalized away, and another
// project keeps an order of its own (task 101, ADR 0024).
func TestSettingsService_SceneOrder(t *testing.T) {
	ctx := context.Background()
	service := newSettingsService(t)

	project := uuid.MustParse("b0000000-0000-4000-8000-000000000001")
	otherProject := uuid.MustParse("b0000000-0000-4000-8000-000000000002")
	first := uuid.MustParse("c1d2e3f4-0001-4000-8000-000000000001")
	second := uuid.MustParse("c1d2e3f4-0002-4000-8000-000000000002")

	empty, err := service.SceneOrder(ctx, project)
	if err != nil {
		t.Fatalf("SceneOrder of a project never arranged: %v", err)
	}
	if empty.Version != 0 || len(empty.IDs) != 0 {
		t.Errorf("a project never arranged: version %d, ids %v; want 0 and none", empty.Version, empty.IDs)
	}

	// The first write states Version 0 and places two Scenes; the repetition
	// and the zero ID are dropped.
	saved, err := service.SetSceneOrder(ctx, project, 0, []uuid.UUID{second, uuid.Nil, second, first})
	if err != nil {
		t.Fatalf("SetSceneOrder the first time: %v", err)
	}
	if saved.Version != 1 {
		t.Errorf("the first write stored version %d, want 1", saved.Version)
	}
	if len(saved.IDs) != 2 || saved.IDs[0] != second || saved.IDs[1] != first {
		t.Errorf("the stored order: %v, want [second, first]", saved.IDs)
	}

	// Other projects are separate settings, and the project order of the same
	// person is not one of them.
	other, err := service.SceneOrder(ctx, otherProject)
	if err != nil {
		t.Fatalf("SceneOrder of another project: %v", err)
	}
	if other.Version != 0 || len(other.IDs) != 0 {
		t.Errorf("another project inherited the order: version %d, ids %v", other.Version, other.IDs)
	}
	projectOrder, err := service.ProjectOrder(ctx)
	if err != nil {
		t.Fatalf("ProjectOrder: %v", err)
	}
	if projectOrder.Version != 0 || len(projectOrder.IDs) != 0 {
		t.Errorf("a Scene order became the project order: version %d, ids %v",
			projectOrder.Version, projectOrder.IDs)
	}

	// A write at the stale Version 0 is refused rather than overwriting the
	// order another tab stored.
	if _, err := service.SetSceneOrder(ctx, project, 0, []uuid.UUID{first}); !errors.Is(err, settings.ErrSettingsConflict) {
		t.Errorf("a stale write: %v, want ErrSettingsConflict", err)
	}

	updated, err := service.SetSceneOrder(ctx, project, saved.Version, []uuid.UUID{first})
	if err != nil {
		t.Fatalf("SetSceneOrder at the version read: %v", err)
	}
	if updated.Version != 2 || len(updated.IDs) != 1 || updated.IDs[0] != first {
		t.Errorf("the updated order: version %d, ids %v; want 2 and [first]", updated.Version, updated.IDs)
	}

	// An order of no Scene is [] — never null — at the next Version.
	cleared, err := service.SetSceneOrder(ctx, project, updated.Version, nil)
	if err != nil {
		t.Fatalf("SetSceneOrder an empty order: %v", err)
	}
	if cleared.Version != 3 {
		t.Errorf("the empty write stored version %d, want 3", cleared.Version)
	}
	if cleared.IDs == nil || len(cleared.IDs) != 0 {
		t.Errorf("an empty order: %v, want an empty slice", cleared.IDs)
	}

	// An ID of a Scene this project does not have is tolerated: the order is a
	// view of the list, and the client ignores what is gone (ADR 0024).
	gone := uuid.MustParse("c1d2e3f4-0009-4000-8000-000000000009")
	tolerated, err := service.SetSceneOrder(ctx, project, cleared.Version, []uuid.UUID{gone})
	if err != nil {
		t.Fatalf("SetSceneOrder with an ID the project lacks: %v", err)
	}
	if tolerated.Version != 4 || len(tolerated.IDs) != 1 || tolerated.IDs[0] != gone {
		t.Errorf("the tolerated write: version %d, ids %v", tolerated.Version, tolerated.IDs)
	}
}
