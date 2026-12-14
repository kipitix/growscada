package runtime

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"

	recordv0 "github.com/kipitix/growscada/contract/record/v0"
	runtimeapp "github.com/kipitix/growscada/internal/server/application/runtime"
)

// activityRepositoryPostgres is the Runtime node's store of Activity
// (task 47, ADR 0030): runtime.activities, append-only rows beside the
// Journal. It never updates or deletes a row; the rows go with their Project
// through the foreign key.
type activityRepositoryPostgres struct {
	db *sql.DB
}

var _ runtimeapp.ActivityRepository = (*activityRepositoryPostgres)(nil)

// NewActivityRepositoryPostgres returns the repository of Activity.
func NewActivityRepositoryPostgres(aDb *sql.DB) runtimeapp.ActivityRepository {
	return &activityRepositoryPostgres{db: aDb}
}

// Insert appends one Activity row and returns the record with the sequence
// the table assigned. The timestamp stays as the caller stated it in RFC 3339.
func (r activityRepositoryPostgres) Insert(ctx context.Context, activity recordv0.Activity) (recordv0.Activity, error) {
	if err := liveProject(ctx, r.db, activity.ProjectID); err != nil {
		return recordv0.Activity{}, err
	}
	row, err := encodeActivity(activity)
	if err != nil {
		return recordv0.Activity{}, err
	}
	var seq int64
	if err := r.db.QueryRowContext(ctx,
		`INSERT INTO runtime.activities (project_id, at_position, "timestamp", actor, action, scene_id, widget_id)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING seq`,
		row.ProjectID, row.AtPosition, row.Timestamp, row.Actor, row.Action, row.SceneID, nullableUUID(row.WidgetID),
	).Scan(&seq); err != nil {
		return recordv0.Activity{}, fmt.Errorf("cannot append activity %s of project %s: %w", row.Action, row.ProjectID, err)
	}
	activity.Seq = seq
	return activity, nil
}

// StateAt reads the activities needed to compute the active state at Journal
// position at: the rows after the last deployment entry at or before at,
// recorded up to the timestamp of the last Journal entry at or before at
// (task 47, ADR 0030). It returns that reference time and whether it exists;
// no Journal entry at or before at means no activities.
func (r activityRepositoryPostgres) StateAt(ctx context.Context, projectID uuid.UUID, at int64) ([]recordv0.Activity, time.Time, bool, error) {
	if err := liveProject(ctx, r.db, projectID); err != nil {
		return nil, time.Time{}, false, err
	}
	var atTime time.Time
	err := r.db.QueryRowContext(ctx,
		`SELECT ts FROM runtime.journal
		 WHERE project_id = $1 AND seq <= $2
		 ORDER BY seq DESC LIMIT 1`,
		projectID, at,
	).Scan(&atTime)
	if err == sql.ErrNoRows {
		return nil, time.Time{}, false, nil
	}
	if err != nil {
		return nil, time.Time{}, false, fmt.Errorf("cannot read the journal time of project %s at %d: %w", projectID, at, err)
	}
	var boundary int64
	if err := r.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(seq), 0) FROM runtime.journal
		 WHERE project_id = $1 AND type = 'deployment' AND seq <= $2`,
		projectID, at,
	).Scan(&boundary); err != nil {
		return nil, time.Time{}, false, fmt.Errorf("cannot read the deployment boundary of project %s at %d: %w", projectID, at, err)
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+activityColumns+`
		 FROM runtime.activities
		 WHERE project_id = $1 AND at_position >= $2 AND at_position <= $3 AND "timestamp" <= $4
		 ORDER BY seq`,
		projectID, boundary, at, atTime,
	)
	if err != nil {
		return nil, time.Time{}, false, fmt.Errorf("cannot read activity state of project %s at %d: %w", projectID, at, err)
	}
	defer rows.Close()
	activities := make([]recordv0.Activity, 0)
	for rows.Next() {
		row, err := scanActivityRow(rows)
		if err != nil {
			return nil, time.Time{}, false, fmt.Errorf("cannot scan activity of project %s: %w", projectID, err)
		}
		activity, err := decodeActivity(row)
		if err != nil {
			return nil, time.Time{}, false, err
		}
		activities = append(activities, activity)
	}
	if err := rows.Err(); err != nil {
		return nil, time.Time{}, false, fmt.Errorf("cannot iterate over activity of project %s: %w", projectID, err)
	}
	return activities, atTime.UTC(), true, nil
}

// Page returns the Project's activities whose timestamp is in [from, to], in
// the order of their sequence, at most limit of them.
func (r activityRepositoryPostgres) Page(ctx context.Context, projectID uuid.UUID, from, to time.Time, limit int) ([]recordv0.Activity, error) {
	if err := liveProject(ctx, r.db, projectID); err != nil {
		return nil, err
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT `+activityColumns+`
		 FROM runtime.activities
		 WHERE project_id = $1 AND "timestamp" >= $2 AND "timestamp" <= $3
		 ORDER BY seq
		 LIMIT $4`,
		projectID, from.UTC(), to.UTC(), limit,
	)
	if err != nil {
		return nil, fmt.Errorf("cannot read activity of project %s between %s and %s: %w", projectID, from, to, err)
	}
	defer rows.Close()
	activities := make([]recordv0.Activity, 0, limit)
	for rows.Next() {
		row, err := scanActivityRow(rows)
		if err != nil {
			return nil, fmt.Errorf("cannot scan activity of project %s: %w", projectID, err)
		}
		activity, err := decodeActivity(row)
		if err != nil {
			return nil, err
		}
		activities = append(activities, activity)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("cannot iterate over activity of project %s: %w", projectID, err)
	}
	return activities, nil
}

// nullableUUID turns a nullable UUID into the argument lib/pq encodes as SQL
// NULL when invalid.
func nullableUUID(id uuid.NullUUID) any {
	if !id.Valid {
		return nil
	}
	return id.UUID
}
