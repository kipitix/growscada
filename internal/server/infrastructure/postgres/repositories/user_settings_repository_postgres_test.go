package repositories_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/kipitix/growscada/internal/server/domain/id"
	"github.com/kipitix/growscada/internal/server/domain/organization"
	"github.com/kipitix/growscada/internal/server/domain/settings"
	"github.com/kipitix/growscada/internal/server/infrastructure/postgres/repositories"
)

var (
	firstLibrary  = uuid.MustParse("d0000000-0000-4000-8000-000000000001")
	secondLibrary = uuid.MustParse("d0000000-0000-4000-8000-000000000002")
)

// cleanUserSettings removes every per-user setting written by a test.
func cleanUserSettings(t *testing.T) {
	t.Helper()
	if _, err := testDB.ExecContext(context.Background(), `DELETE FROM user_settings`); err != nil {
		t.Fatalf("cleanUserSettings: %v", err)
	}
}

// TestUserSettings_InsertFindAndUpdate covers the life of one setting (task
// 81): nothing stored, the first write inserts at Version 1, and every later
// write raises the Version (ADR 0024).
func TestUserSettings_InsertFindAndUpdate(t *testing.T) {
	cleanUserSettings(t)
	repo := repositories.NewUserSettingsRepositoryPostgres(testDB)
	ctx := context.Background()
	own, org := settings.SingleUser(), soleOrganization(t)

	if _, ok, err := repo.FindLibraryOrder(ctx, own, org); err != nil || ok {
		t.Fatalf("Find of settings nobody wrote: %t, %v", ok, err)
	}

	empty := settings.Empty(own, org)
	saved, err := repo.SaveLibraryOrder(ctx, empty.WithOrder(settings.NewOrder([]uuid.UUID{secondLibrary, firstLibrary})))
	if err != nil {
		t.Fatalf("Save the first order: %v", err)
	}
	if saved.Version().Number() != 1 {
		t.Errorf("the first write stored version %d, want 1", saved.Version().Number())
	}

	found, ok, err := repo.FindLibraryOrder(ctx, own, org)
	if err != nil || !ok {
		t.Fatalf("Find after the insert: %t, %v", ok, err)
	}
	if found.Version().Number() != 1 {
		t.Errorf("the stored version: %d, want 1", found.Version().Number())
	}
	if got := found.Order().IDs(); len(got) != 2 || got[0] != secondLibrary || got[1] != firstLibrary {
		t.Errorf("the stored order: %v", got)
	}
	if found.Owner() != own || found.OrganizationID() != org {
		t.Errorf("the stored settings belong to %s in %s", found.Owner(), found.OrganizationID())
	}

	// A find of another owner finds nothing: the setting is one person's.
	other := id.NewID(id.IDWithUUID[settings.User](uuid.New()))
	if _, ok, err := repo.FindLibraryOrder(ctx, other, org); err != nil || ok {
		t.Errorf("Find of another owner: %t, %v", ok, err)
	}
	// And a write of another owner leaves this one's row as it is.
	if _, err := repo.SaveLibraryOrder(ctx, settings.Empty(other, org).
		WithOrder(settings.NewOrder([]uuid.UUID{firstLibrary}))); err != nil {
		t.Fatalf("Save for another owner: %v", err)
	}
	if mine, ok, err := repo.FindLibraryOrder(ctx, own, org); err != nil || !ok {
		t.Fatalf("Find after another owner's write: %t, %v", ok, err)
	} else if got := mine.Order().IDs(); len(got) != 2 || got[0] != secondLibrary || got[1] != firstLibrary {
		t.Errorf("another owner's write changed the order: %v", got)
	}

	updated, err := repo.SaveLibraryOrder(ctx, found.WithOrder(settings.NewOrder([]uuid.UUID{firstLibrary})))
	if err != nil {
		t.Fatalf("Save the second order: %v", err)
	}
	if updated.Version().Number() != 2 {
		t.Errorf("the second write stored version %d, want 2", updated.Version().Number())
	}
	found, ok, err = repo.FindLibraryOrder(ctx, own, org)
	if err != nil || !ok {
		t.Fatalf("Find after the update: %t, %v", ok, err)
	}
	if got := found.Order().IDs(); len(got) != 1 || got[0] != firstLibrary {
		t.Errorf("the updated order: %v", got)
	}
}

// TestUserSettings_StaleVersionIsAConflict: two writers that read one Version
// do not overwrite each other silently; the first insert of a row another
// write created is a conflict too (task 81).
func TestUserSettings_StaleVersionIsAConflict(t *testing.T) {
	cleanUserSettings(t)
	repo := repositories.NewUserSettingsRepositoryPostgres(testDB)
	ctx := context.Background()
	own, org := settings.SingleUser(), soleOrganization(t)
	empty := settings.Empty(own, org)

	first, err := repo.SaveLibraryOrder(ctx, empty.WithOrder(settings.NewOrder([]uuid.UUID{firstLibrary})))
	if err != nil {
		t.Fatalf("Save the first order: %v", err)
	}
	if _, err := repo.SaveLibraryOrder(ctx, empty.WithOrder(settings.NewOrder([]uuid.UUID{secondLibrary}))); !errors.Is(err, settings.ErrSettingsConflict) {
		t.Errorf("a second insert of one setting: %v, want ErrSettingsConflict", err)
	}

	// Two writers that read Version 1: the second write is refused, and the
	// order the first one stored stays.
	if _, err := repo.SaveLibraryOrder(ctx, first.WithOrder(settings.NewOrder([]uuid.UUID{secondLibrary}))); err != nil {
		t.Fatalf("Save at the version read: %v", err)
	}
	if _, err := repo.SaveLibraryOrder(ctx, first.WithOrder(settings.NewOrder([]uuid.UUID{firstLibrary}))); !errors.Is(err, settings.ErrSettingsConflict) {
		t.Errorf("a write at a stale version: %v, want ErrSettingsConflict", err)
	}
	found, ok, err := repo.FindLibraryOrder(ctx, own, org)
	if err != nil || !ok {
		t.Fatalf("Find after the conflicts: %t, %v", ok, err)
	}
	if got := found.Order().IDs(); len(got) != 1 || got[0] != secondLibrary {
		t.Errorf("a refused write changed the order: %v", got)
	}
}

// TestUserSettings_OrganizationsAreApart: the same person keeps a different
// order per Organization, so a new tenant starts from an empty one (task 81).
func TestUserSettings_OrganizationsAreApart(t *testing.T) {
	cleanUserSettings(t)
	repo := repositories.NewUserSettingsRepositoryPostgres(testDB)
	ctx := context.Background()
	own := settings.SingleUser()
	firstOrg := soleOrganization(t)

	var secondOrg uuid.UUID
	if err := testDB.QueryRowContext(ctx,
		`INSERT INTO organizations (id, name) VALUES ($1, 'Second') RETURNING id`,
		uuid.New(),
	).Scan(&secondOrg); err != nil {
		t.Fatalf("insert the second organization: %v", err)
	}
	otherOrg := id.NewID(id.IDWithUUID[organization.Organization](secondOrg))
	// The package's other tests read the sole Organization the migrations
	// create: the second one goes away with the settings that reference it.
	t.Cleanup(func() {
		if _, err := testDB.ExecContext(context.Background(),
			`DELETE FROM user_settings WHERE organization_id = $1`, secondOrg); err != nil {
			t.Errorf("clean the second organization's settings: %v", err)
		}
		if _, err := testDB.ExecContext(context.Background(),
			`DELETE FROM organizations WHERE id = $1`, secondOrg); err != nil {
			t.Errorf("clean the second organization: %v", err)
		}
	})

	if _, err := repo.SaveLibraryOrder(ctx, settings.Empty(own, firstOrg).
		WithOrder(settings.NewOrder([]uuid.UUID{firstLibrary}))); err != nil {
		t.Fatalf("Save in the first organization: %v", err)
	}
	if _, ok, err := repo.FindLibraryOrder(ctx, own, otherOrg); err != nil || ok {
		t.Errorf("the second organization has the first one's order: %t, %v", ok, err)
	}
	if _, err := repo.SaveLibraryOrder(ctx, settings.Empty(own, otherOrg).
		WithOrder(settings.NewOrder([]uuid.UUID{secondLibrary}))); err != nil {
		t.Fatalf("Save in the second organization: %v", err)
	}

	first, ok, err := repo.FindLibraryOrder(ctx, own, firstOrg)
	if err != nil || !ok {
		t.Fatalf("Find in the first organization: %t, %v", ok, err)
	}
	second, ok, err := repo.FindLibraryOrder(ctx, own, otherOrg)
	if err != nil || !ok {
		t.Fatalf("Find in the second organization: %t, %v", ok, err)
	}
	if got := first.Order().IDs(); len(got) != 1 || got[0] != firstLibrary {
		t.Errorf("the first organization's order: %v", got)
	}
	if got := second.Order().IDs(); len(got) != 1 || got[0] != secondLibrary {
		t.Errorf("the second organization's order: %v", got)
	}
}

// raceWrites runs every write at once, from one start, and returns their
// errors in order.
func raceWrites(writes ...func() error) []error {
	errs := make([]error, len(writes))
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(len(writes))
	for i, write := range writes {
		go func(i int, write func() error) {
			defer wg.Done()
			<-start
			errs[i] = write()
		}(i, write)
	}
	close(start)
	wg.Wait()
	return errs
}

// TestUserSettings_RacingWrites_OneWins: two writers that read one Version do
// not overwrite each other. The insert and the update are each one statement
// whose compare-and-swap lets a single writer through and answers the other
// ErrSettingsConflict (task 81, ADR 0024).
func TestUserSettings_RacingWrites_OneWins(t *testing.T) {
	cleanUserSettings(t)
	repo := repositories.NewUserSettingsRepositoryPostgres(testDB)
	ctx := context.Background()
	own, org := settings.SingleUser(), soleOrganization(t)
	empty := settings.Empty(own, org)

	checkOneWins := func(t *testing.T, errs []error) {
		t.Helper()
		var won, conflicted int
		for _, err := range errs {
			switch {
			case err == nil:
				won++
			case errors.Is(err, settings.ErrSettingsConflict):
				conflicted++
			default:
				t.Fatalf("a racing write: %v", err)
			}
		}
		if won != 1 || conflicted != 1 {
			t.Errorf("winners %d, conflicts %d; want one and one", won, conflicted)
		}
	}

	// Two first writes of one setting, both at the initial Version.
	inserts := raceWrites(
		func() error {
			_, err := repo.SaveLibraryOrder(ctx, empty.WithOrder(settings.NewOrder([]uuid.UUID{firstLibrary})))
			return err
		},
		func() error {
			_, err := repo.SaveLibraryOrder(ctx, empty.WithOrder(settings.NewOrder([]uuid.UUID{secondLibrary})))
			return err
		},
	)
	checkOneWins(t, inserts)

	stored, ok, err := repo.FindLibraryOrder(ctx, own, org)
	if err != nil || !ok {
		t.Fatalf("Find after the racing inserts: %t, %v", ok, err)
	}
	if stored.Version().Number() != 1 {
		t.Fatalf("the racing inserts stored version %d, want 1", stored.Version().Number())
	}

	// Two updates of the row they both read at that Version.
	updates := raceWrites(
		func() error {
			_, err := repo.SaveLibraryOrder(ctx, stored.WithOrder(settings.NewOrder([]uuid.UUID{firstLibrary})))
			return err
		},
		func() error {
			_, err := repo.SaveLibraryOrder(ctx, stored.WithOrder(settings.NewOrder([]uuid.UUID{secondLibrary})))
			return err
		},
	)
	checkOneWins(t, updates)

	stored, ok, err = repo.FindLibraryOrder(ctx, own, org)
	if err != nil || !ok {
		t.Fatalf("Find after the racing updates: %t, %v", ok, err)
	}
	if stored.Version().Number() != 2 {
		t.Errorf("the racing updates stored version %d, want 2", stored.Version().Number())
	}
	if got := stored.Order().IDs(); len(got) != 1 {
		t.Errorf("the order after the racing updates: %v", got)
	}
}

// TestUserSettings_ProjectOrderIsItsOwnRow: the project order is a second
// setting of the same person — another row, its own Version, its own payload —
// and neither write touches the other (task 83).
func TestUserSettings_ProjectOrderIsItsOwnRow(t *testing.T) {
	cleanUserSettings(t)
	repo := repositories.NewUserSettingsRepositoryPostgres(testDB)
	ctx := context.Background()
	own, org := settings.SingleUser(), soleOrganization(t)

	if _, ok, err := repo.FindProjectOrder(ctx, own, org); err != nil || ok {
		t.Fatalf("Find of a project order nobody wrote: %t, %v", ok, err)
	}

	firstProject := uuid.MustParse("b0000000-0000-4000-8000-000000000001")
	secondProject := uuid.MustParse("b0000000-0000-4000-8000-000000000002")

	if _, err := repo.SaveLibraryOrder(ctx, settings.Empty(own, org).
		WithOrder(settings.NewOrder([]uuid.UUID{firstLibrary}))); err != nil {
		t.Fatalf("Save the library order: %v", err)
	}
	saved, err := repo.SaveProjectOrder(ctx, settings.Empty(own, org).
		WithOrder(settings.NewOrder([]uuid.UUID{secondProject, firstProject})))
	if err != nil {
		t.Fatalf("Save the project order: %v", err)
	}
	if saved.Version().Number() != 1 {
		t.Errorf("the first project write stored version %d, want 1", saved.Version().Number())
	}

	found, ok, err := repo.FindProjectOrder(ctx, own, org)
	if err != nil || !ok {
		t.Fatalf("Find after the insert: %t, %v", ok, err)
	}
	if got := found.Order().IDs(); len(got) != 2 || got[0] != secondProject || got[1] != firstProject {
		t.Errorf("the stored project order: %v", got)
	}
	// The library order of the same person is still its own.
	libs, ok, err := repo.FindLibraryOrder(ctx, own, org)
	if err != nil || !ok {
		t.Fatalf("Find the library order: %t, %v", ok, err)
	}
	if got := libs.Order().IDs(); len(got) != 1 || got[0] != firstLibrary {
		t.Errorf("the project write changed the library order: %v", got)
	}
	if libs.Version().Number() != 1 {
		t.Errorf("the library order moved to version %d", libs.Version().Number())
	}

	updated, err := repo.SaveProjectOrder(ctx, found.WithOrder(settings.NewOrder([]uuid.UUID{firstProject})))
	if err != nil {
		t.Fatalf("Save the project order again: %v", err)
	}
	if updated.Version().Number() != 2 {
		t.Errorf("the second project write stored version %d, want 2", updated.Version().Number())
	}
	// A write at the version it was read at is refused once another one landed.
	if _, err := repo.SaveProjectOrder(ctx, found.WithOrder(settings.NewOrder([]uuid.UUID{secondProject}))); !errors.Is(err, settings.ErrSettingsConflict) {
		t.Errorf("a stale project write: %v, want ErrSettingsConflict", err)
	}
	if again, ok, err := repo.FindProjectOrder(ctx, own, org); err != nil || !ok {
		t.Fatalf("Find after the stale write: %t, %v", ok, err)
	} else if got := again.Order().IDs(); len(got) != 1 || got[0] != firstProject {
		t.Errorf("the stale write changed the project order: %v", got)
	}
}

// TestUserSettings_WidgetTypeOrderIsPerLibrary: the order of one library's
// WidgetTypes is a setting of its own — the key names the library, so two
// libraries keep separate rows, payloads and Versions, and neither the
// library order nor the other library's order moves (task 99, ADR 0024).
func TestUserSettings_WidgetTypeOrderIsPerLibrary(t *testing.T) {
	cleanUserSettings(t)
	repo := repositories.NewUserSettingsRepositoryPostgres(testDB)
	ctx := context.Background()
	own, org := settings.SingleUser(), soleOrganization(t)

	firstLibraryID := uuid.MustParse("d0000000-0000-4000-8000-000000000001")
	secondLibraryID := uuid.MustParse("d0000000-0000-4000-8000-000000000002")
	firstType := uuid.MustParse("a1b2c3d4-0001-4000-8000-000000000001")
	secondType := uuid.MustParse("a1b2c3d4-0002-4000-8000-000000000002")
	thirdType := uuid.MustParse("a1b2c3d4-0005-4000-8000-000000000003")

	if _, ok, err := repo.FindWidgetTypeOrder(ctx, own, org, firstLibraryID); err != nil || ok {
		t.Fatalf("Find of an order nobody wrote: %t, %v", ok, err)
	}

	saved, err := repo.SaveWidgetTypeOrder(ctx,
		settings.Empty(own, org).WithOrder(settings.NewOrder([]uuid.UUID{thirdType, firstType})), firstLibraryID)
	if err != nil {
		t.Fatalf("Save the first library's order: %v", err)
	}
	if saved.Version().Number() != 1 {
		t.Errorf("the first write stored version %d, want 1", saved.Version().Number())
	}

	// The second library has no order yet: the key, not the payload, keeps
	// the two apart.
	if _, ok, err := repo.FindWidgetTypeOrder(ctx, own, org, secondLibraryID); err != nil || ok {
		t.Fatalf("the second library found an order: %t, %v", ok, err)
	}
	if _, err := repo.SaveWidgetTypeOrder(ctx,
		settings.Empty(own, org).WithOrder(settings.NewOrder([]uuid.UUID{secondType})), secondLibraryID); err != nil {
		t.Fatalf("Save the second library's order: %v", err)
	}

	first, ok, err := repo.FindWidgetTypeOrder(ctx, own, org, firstLibraryID)
	if err != nil || !ok {
		t.Fatalf("Find the first library's order: %t, %v", ok, err)
	}
	if got := first.Order().IDs(); len(got) != 2 || got[0] != thirdType || got[1] != firstType {
		t.Errorf("the first library's order: %v", got)
	}
	second, ok, err := repo.FindWidgetTypeOrder(ctx, own, org, secondLibraryID)
	if err != nil || !ok {
		t.Fatalf("Find the second library's order: %t, %v", ok, err)
	}
	if got := second.Order().IDs(); len(got) != 1 || got[0] != secondType {
		t.Errorf("the second library's order: %v", got)
	}
	if second.Version().Number() != 1 {
		t.Errorf("the second library's order is at version %d, want 1", second.Version().Number())
	}
	// Neither the library order nor the project order is a row of this kind.
	if _, ok, err := repo.FindLibraryOrder(ctx, own, org); err != nil || ok {
		t.Errorf("a WidgetType order became the library order: %t, %v", ok, err)
	}

	updated, err := repo.SaveWidgetTypeOrder(ctx,
		first.WithOrder(settings.NewOrder([]uuid.UUID{firstType})), firstLibraryID)
	if err != nil {
		t.Fatalf("Save the first library's order again: %v", err)
	}
	if updated.Version().Number() != 2 {
		t.Errorf("the second write stored version %d, want 2", updated.Version().Number())
	}
	// A write at the Version it was read at is refused once another landed,
	// and the other library's row is untouched.
	if _, err := repo.SaveWidgetTypeOrder(ctx,
		first.WithOrder(settings.NewOrder([]uuid.UUID{thirdType})), firstLibraryID); !errors.Is(err, settings.ErrSettingsConflict) {
		t.Errorf("a stale WidgetType order write: %v, want ErrSettingsConflict", err)
	}
	if again, ok, err := repo.FindWidgetTypeOrder(ctx, own, org, firstLibraryID); err != nil || !ok {
		t.Fatalf("Find after the stale write: %t, %v", ok, err)
	} else if got := again.Order().IDs(); len(got) != 1 || got[0] != firstType {
		t.Errorf("the stale write changed the order: %v", got)
	}
	if other, ok, err := repo.FindWidgetTypeOrder(ctx, own, org, secondLibraryID); err != nil || !ok {
		t.Fatalf("Find the second library's order after the writes: %t, %v", ok, err)
	} else if other.Version().Number() != 1 || len(other.Order().IDs()) != 1 || other.Order().IDs()[0] != secondType {
		t.Errorf("the first library's writes changed the second library's order: %v at %s",
			other.Order().IDs(), other.Version())
	}
}

// TestUserSettings_SceneOrderIsPerProject: the order of one project's Scenes is
// a row of its own, keyed by the project, next to the project order and the
// orders of libraries' types and never one of them (task 101, ADR 0024).
func TestUserSettings_SceneOrderIsPerProject(t *testing.T) {
	cleanUserSettings(t)
	repo := repositories.NewUserSettingsRepositoryPostgres(testDB)
	ctx := context.Background()
	own, org := settings.SingleUser(), soleOrganization(t)

	firstProjectID := uuid.MustParse("b0000000-0000-4000-8000-000000000001")
	secondProjectID := uuid.MustParse("b0000000-0000-4000-8000-000000000002")
	firstScene := uuid.MustParse("c1d2e3f4-0001-4000-8000-000000000001")
	secondScene := uuid.MustParse("c1d2e3f4-0002-4000-8000-000000000002")

	if _, ok, err := repo.FindSceneOrder(ctx, own, org, firstProjectID); err != nil || ok {
		t.Fatalf("Find of an order nobody wrote: %t, %v", ok, err)
	}

	saved, err := repo.SaveSceneOrder(ctx,
		settings.Empty(own, org).WithOrder(settings.NewOrder([]uuid.UUID{secondScene, firstScene})), firstProjectID)
	if err != nil {
		t.Fatalf("Save the first project's order: %v", err)
	}
	if saved.Version().Number() != 1 {
		t.Errorf("the first write stored version %d, want 1", saved.Version().Number())
	}

	// The second project has no order yet: the key, not the payload, keeps the
	// two apart.
	if _, ok, err := repo.FindSceneOrder(ctx, own, org, secondProjectID); err != nil || ok {
		t.Fatalf("the second project found an order: %t, %v", ok, err)
	}
	if _, err := repo.SaveSceneOrder(ctx,
		settings.Empty(own, org).WithOrder(settings.NewOrder([]uuid.UUID{firstScene})), secondProjectID); err != nil {
		t.Fatalf("Save the second project's order: %v", err)
	}

	first, ok, err := repo.FindSceneOrder(ctx, own, org, firstProjectID)
	if err != nil || !ok {
		t.Fatalf("Find the first project's order: %t, %v", ok, err)
	}
	if got := first.Order().IDs(); len(got) != 2 || got[0] != secondScene || got[1] != firstScene {
		t.Errorf("the first project's order: %v", got)
	}
	second, ok, err := repo.FindSceneOrder(ctx, own, org, secondProjectID)
	if err != nil || !ok {
		t.Fatalf("Find the second project's order: %t, %v", ok, err)
	}
	if got := second.Order().IDs(); len(got) != 1 || got[0] != firstScene {
		t.Errorf("the second project's order: %v", got)
	}
	// Neither the project order nor a library's type order is a row of this
	// kind.
	if _, ok, err := repo.FindProjectOrder(ctx, own, org); err != nil || ok {
		t.Errorf("a Scene order became the project order: %t, %v", ok, err)
	}

	updated, err := repo.SaveSceneOrder(ctx,
		first.WithOrder(settings.NewOrder([]uuid.UUID{firstScene})), firstProjectID)
	if err != nil {
		t.Fatalf("Save the first project's order again: %v", err)
	}
	if updated.Version().Number() != 2 {
		t.Errorf("the second write stored version %d, want 2", updated.Version().Number())
	}
	// A write at the Version it was read at is refused once another landed.
	if _, err := repo.SaveSceneOrder(ctx,
		first.WithOrder(settings.NewOrder([]uuid.UUID{secondScene})), firstProjectID); !errors.Is(err, settings.ErrSettingsConflict) {
		t.Errorf("a stale Scene order write: %v, want ErrSettingsConflict", err)
	}
	if again, ok, err := repo.FindSceneOrder(ctx, own, org, firstProjectID); err != nil || !ok {
		t.Fatalf("Find after the stale write: %t, %v", ok, err)
	} else if got := again.Order().IDs(); len(got) != 1 || got[0] != firstScene {
		t.Errorf("the stale write changed the order: %v", got)
	}
}

// TestUserSettings_TagOrderIsPerProject: the order of one project's Tags is a
// row of its own, keyed by the project, next to the scene order and never one
// of them (task 102, ADR 0024).
func TestUserSettings_TagOrderIsPerProject(t *testing.T) {
	cleanUserSettings(t)
	repo := repositories.NewUserSettingsRepositoryPostgres(testDB)
	ctx := context.Background()
	own, org := settings.SingleUser(), soleOrganization(t)

	firstProjectID := uuid.MustParse("b0000000-0000-4000-8000-000000000001")
	secondProjectID := uuid.MustParse("b0000000-0000-4000-8000-000000000002")
	firstTag := uuid.MustParse("6ba7b818-9dad-11d1-80b4-00c04fd430c8")
	secondTag := uuid.MustParse("6ba7b815-9dad-11d1-80b4-00c04fd430c8")

	if _, ok, err := repo.FindTagOrder(ctx, own, org, firstProjectID); err != nil || ok {
		t.Fatalf("Find of an order nobody wrote: %t, %v", ok, err)
	}

	saved, err := repo.SaveTagOrder(ctx,
		settings.Empty(own, org).WithOrder(settings.NewOrder([]uuid.UUID{secondTag, firstTag})), firstProjectID)
	if err != nil {
		t.Fatalf("Save the first project's order: %v", err)
	}
	if saved.Version().Number() != 1 {
		t.Errorf("the first write stored version %d, want 1", saved.Version().Number())
	}

	// The second project has no order yet: the key, not the payload, keeps the
	// two apart.
	if _, ok, err := repo.FindTagOrder(ctx, own, org, secondProjectID); err != nil || ok {
		t.Fatalf("the second project found an order: %t, %v", ok, err)
	}

	first, ok, err := repo.FindTagOrder(ctx, own, org, firstProjectID)
	if err != nil || !ok {
		t.Fatalf("Find the first project's order: %t, %v", ok, err)
	}
	if got := first.Order().IDs(); len(got) != 2 || got[0] != secondTag || got[1] != firstTag {
		t.Errorf("the first project's order: %v", got)
	}
	// A Tag order is neither the scene order of the project nor a library's
	// type order.
	if _, ok, err := repo.FindSceneOrder(ctx, own, org, firstProjectID); err != nil || ok {
		t.Errorf("a Tag order became the scene order: %t, %v", ok, err)
	}

	updated, err := repo.SaveTagOrder(ctx,
		first.WithOrder(settings.NewOrder([]uuid.UUID{firstTag})), firstProjectID)
	if err != nil {
		t.Fatalf("Save the first project's order again: %v", err)
	}
	if updated.Version().Number() != 2 {
		t.Errorf("the second write stored version %d, want 2", updated.Version().Number())
	}
	// A write at the Version it was read at is refused once another landed.
	if _, err := repo.SaveTagOrder(ctx,
		first.WithOrder(settings.NewOrder([]uuid.UUID{secondTag})), firstProjectID); !errors.Is(err, settings.ErrSettingsConflict) {
		t.Errorf("a stale Tag order write: %v, want ErrSettingsConflict", err)
	}
}
