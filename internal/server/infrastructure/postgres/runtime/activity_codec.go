package runtime

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	recordv0 "github.com/kipitix/growscada/contract/record/v0"
)

// activityRow is one row of runtime.activities as the codec reads and writes
// it. Activity has no stored payload or schema_version column: the row's
// columns are the whole record (ADR 0030).
type activityRow struct {
	Seq        int64
	ProjectID  uuid.UUID
	AtPosition int64
	Timestamp  time.Time
	Actor      string
	Action     string
	SceneID    uuid.UUID
	WidgetID   uuid.NullUUID
}

// encodeActivity turns a record into the row it is stored as. The timestamp
// is RFC 3339 in the record; a row is always the record contract's current
// schema version, so another version is refused.
func encodeActivity(activity recordv0.Activity) (activityRow, error) {
	if activity.SchemaVersion != recordv0.SchemaVersion() {
		return activityRow{}, fmt.Errorf("cannot encode an activity of schema version %s: this server writes %s",
			activity.SchemaVersion, recordv0.SchemaVersion())
	}
	at, err := time.Parse(time.RFC3339, activity.Timestamp)
	if err != nil {
		return activityRow{}, fmt.Errorf("cannot parse the timestamp of activity %d %q: %w", activity.Seq, activity.Timestamp, err)
	}
	if activity.Action == "" {
		return activityRow{}, fmt.Errorf("cannot encode an activity without an action")
	}
	row := activityRow{
		Seq:        activity.Seq,
		ProjectID:  activity.ProjectID,
		AtPosition: activity.AtPosition,
		Timestamp:  at.UTC(),
		Actor:      activity.Actor,
		Action:     string(activity.Action),
		SceneID:    activity.SceneID,
	}
	if activity.WidgetID != nil {
		row.WidgetID = uuid.NullUUID{UUID: *activity.WidgetID, Valid: true}
	}
	return row, nil
}

// decodeActivity rebuilds an activity from its row. The schema version is the
// one this server writes: the table carries no column for it.
func decodeActivity(row activityRow) (recordv0.Activity, error) {
	activity := recordv0.Activity{
		Header:     recordv0.Header{SchemaVersion: recordv0.SchemaVersion()},
		Seq:        row.Seq,
		AtPosition: row.AtPosition,
		Timestamp:  row.Timestamp.UTC().Format(time.RFC3339),
		ProjectID:  row.ProjectID,
		Actor:      row.Actor,
		Action:     recordv0.ActivityAction(row.Action),
		SceneID:    row.SceneID,
	}
	if row.WidgetID.Valid {
		widgetID := row.WidgetID.UUID
		activity.WidgetID = &widgetID
	}
	return activity, nil
}

// scanActivityRow scans the columns of one runtime.activities row in the
// order every read selects them.
func scanActivityRow(scanner interface{ Scan(...any) error }) (activityRow, error) {
	var row activityRow
	err := scanner.Scan(&row.Seq, &row.ProjectID, &row.AtPosition, &row.Timestamp,
		&row.Actor, &row.Action, &row.SceneID, &row.WidgetID)
	return row, err
}

// activityColumns is the column list matching scanActivityRow.
const activityColumns = `seq, project_id, at_position, "timestamp", actor, action, scene_id, widget_id`
