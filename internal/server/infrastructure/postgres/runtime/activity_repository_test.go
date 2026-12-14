package runtime_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	recordv0 "github.com/kipitix/growscada/contract/record/v0"
	"github.com/kipitix/growscada/internal/server/domain/project"
	runtimepg "github.com/kipitix/growscada/internal/server/infrastructure/postgres/runtime"
)

func activityOf(projectID uuid.UUID, atPosition int64, at time.Time, action recordv0.ActivityAction, sceneID uuid.UUID, widgetID *uuid.UUID) recordv0.Activity {
	return recordv0.Activity{
		Header:     recordv0.Header{SchemaVersion: recordv0.SchemaVersion()},
		AtPosition: atPosition,
		Timestamp:  at.UTC().Format(time.RFC3339),
		ProjectID:  projectID,
		Actor:      "Ada",
		Action:     action,
		SceneID:    sceneID,
		WidgetID:   widgetID,
	}
}

func insertJournalRow(t *testing.T, projectID uuid.UUID, at time.Time, kind string) int64 {
	t.Helper()
	var seq int64
	if err := postgres.DB(t).QueryRowContext(context.Background(),
		`INSERT INTO runtime.journal (project_id, ts, type, payload, schema_version)
		 VALUES ($1, $2, $3, '{}'::jsonb, $4) RETURNING seq`,
		projectID, at, kind, recordv0.SchemaVersion().String(),
	).Scan(&seq); err != nil {
		t.Fatalf("insert journal row: %v", err)
	}
	return seq
}

func TestActivityRepository_InsertStateAtPageAndCascade(t *testing.T) {
	projectID, _ := newProject(t)
	weekly := projectID.UUID()
	repo := runtimepg.NewActivityRepositoryPostgres(postgres.DB(t))
	ctx := context.Background()
	sceneID := uuid.New()
	widgetID := uuid.New()

	base := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	deploySeq := insertJournalRow(t, weekly, base, "deployment")
	tagSeq := insertJournalRow(t, weekly, base.Add(30*time.Second), "tag_state")

	first, err := repo.Insert(ctx, activityOf(weekly, deploySeq, base.Add(time.Second), recordv0.ActivityActionOpenScene, sceneID, nil))
	if err != nil {
		t.Fatalf("Insert first: %v", err)
	}
	if first.Seq <= 0 || first.SchemaVersion != recordv0.SchemaVersion() || first.Action != recordv0.ActivityActionOpenScene {
		t.Errorf("inserted activity: %+v", first)
	}
	second, err := repo.Insert(ctx, activityOf(weekly, deploySeq, base.Add(2*time.Second), recordv0.ActivityActionSelect, sceneID, &widgetID))
	if err != nil {
		t.Fatalf("Insert second: %v", err)
	}
	if second.Seq <= first.Seq {
		t.Errorf("second seq %d not above first %d", second.Seq, first.Seq)
	}
	// At a position before the deployment boundary, the activity is outside the
	// state; after the boundary and journal time, both are included.
	rows, atTime, has, err := repo.StateAt(ctx, weekly, deploySeq-1)
	if err != nil || has || len(rows) != 0 {
		t.Errorf("state before deployment: rows=%+v time=%s has=%v err=%v", rows, atTime, has, err)
	}
	rows, atTime, has, err = repo.StateAt(ctx, weekly, tagSeq)
	if err != nil || !has || len(rows) != 2 {
		t.Fatalf("state at tag position: rows=%d time=%s has=%v err=%v", len(rows), atTime, has, err)
	}
	if !atTime.Equal(base.Add(30 * time.Second)) {
		t.Errorf("state reference time %s", atTime)
	}
	// An activity recorded after the Journal entry's timestamp is not in that
	// position's state.
	late, err := repo.Insert(ctx, activityOf(weekly, tagSeq, base.Add(40*time.Second), recordv0.ActivityActionHoverEnter, sceneID, &widgetID))
	if err != nil {
		t.Fatal(err)
	}
	rows, _, _, err = repo.StateAt(ctx, weekly, tagSeq)
	if err != nil || len(rows) != 2 {
		t.Errorf("state included activity after the position's time: %+v err=%v", rows, err)
	}
	// A later Deployment is the new boundary: activities before it do not
	// survive it.
	secondDeploy := insertJournalRow(t, weekly, base.Add(50*time.Second), "deployment")
	afterDeploy, err := repo.Insert(ctx, activityOf(weekly, secondDeploy, base.Add(51*time.Second), recordv0.ActivityActionOpenScene, sceneID, nil))
	if err != nil {
		t.Fatal(err)
	}
	nextTag := insertJournalRow(t, weekly, base.Add(60*time.Second), "tag_state")
	rows, _, _, err = repo.StateAt(ctx, weekly, nextTag)
	if err != nil || len(rows) != 1 || rows[0].Seq != afterDeploy.Seq {
		t.Errorf("state after second deployment: %+v err=%v", rows, err)
	}
	// Page filters by [from, to] and limit, in sequence order.
	page, err := repo.Page(ctx, weekly, base.Add(time.Second), base.Add(30*time.Second), 100)
	if err != nil {
		t.Fatalf("Page: %v", err)
	}
	if len(page) != 2 || page[0].Seq != first.Seq || page[1].Seq != second.Seq {
		t.Errorf("page %+v", page)
	}
	page, err = repo.Page(ctx, weekly, base, base.Add(time.Minute), 1)
	if err != nil || len(page) != 1 || page[0].Seq != first.Seq {
		t.Errorf("limited page %+v err=%v", page, err)
	}
	if _, err := repo.Page(ctx, weekly, base.Add(2*time.Second), base.Add(time.Minute), 100); err != nil {
		t.Errorf("page with late row: %v", err)
	}
	_ = late
	// A deleted (not live) Project is not found.
	if _, err := postgres.DB(t).ExecContext(ctx, `UPDATE projects SET deleted_at = now() WHERE id = $1`, weekly); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := repo.StateAt(ctx, weekly, tagSeq); !errors.Is(err, project.ErrProjectNotFound) {
		t.Errorf("state of deleted project: %v", err)
	}
	if _, err := repo.Page(ctx, weekly, base, base.Add(time.Minute), 10); !errors.Is(err, project.ErrProjectNotFound) {
		t.Errorf("page of deleted project: %v", err)
	}
	// Deleting the Project row cascades to its Activity.
	if _, err := postgres.DB(t).ExecContext(ctx, `DELETE FROM projects WHERE id = $1`, weekly); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := postgres.DB(t).QueryRowContext(ctx, `SELECT count(*) FROM runtime.activities WHERE project_id = $1`, weekly).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("%d activity rows left after the project was removed", count)
	}
}
