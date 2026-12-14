package runtime

import (
	"testing"
	"time"

	"github.com/google/uuid"

	recordv0 "github.com/kipitix/growscada/contract/record/v0"
)

func TestActivityCodec_RoundTripAndRefusals(t *testing.T) {
	projectID, sceneID, widgetID := uuid.New(), uuid.New(), uuid.New()
	at := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	activity := recordv0.Activity{
		Header:     recordv0.Header{SchemaVersion: recordv0.SchemaVersion()},
		Seq:        3,
		AtPosition: 10,
		Timestamp:  at.Format(time.RFC3339),
		ProjectID:  projectID,
		Actor:      "Ada",
		Action:     recordv0.ActivityActionSelect,
		SceneID:    sceneID,
		WidgetID:   &widgetID,
	}
	row, err := encodeActivity(activity)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if row.WidgetID.Valid != true || row.WidgetID.UUID != widgetID || !row.Timestamp.Equal(at) {
		t.Errorf("encoded row %+v", row)
	}
	decoded, err := decodeActivity(row)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if decoded.Seq != 3 || decoded.AtPosition != 10 || decoded.Actor != "Ada" || decoded.Action != recordv0.ActivityActionSelect ||
		decoded.SceneID != sceneID || decoded.WidgetID == nil || *decoded.WidgetID != widgetID || decoded.SchemaVersion != recordv0.SchemaVersion() {
		t.Errorf("decoded %+v", decoded)
	}
	withoutWidget, err := encodeActivity(recordv0.Activity{
		Header:    recordv0.Header{SchemaVersion: recordv0.SchemaVersion()},
		Timestamp: at.Format(time.RFC3339), ProjectID: projectID, Action: recordv0.ActivityActionOpenScene, SceneID: sceneID,
	})
	if err != nil {
		t.Fatalf("encode without widget: %v", err)
	}
	if withoutWidget.WidgetID.Valid {
		t.Error("nil widget encoded as valid")
	}
	for name, bad := range map[string]recordv0.Activity{
		"foreign version": {Header: recordv0.Header{SchemaVersion: recordv0.SchemaVersion()}, Action: recordv0.ActivityActionOpenScene, Timestamp: at.Format(time.RFC3339)},
		"bad timestamp":   {Header: recordv0.Header{SchemaVersion: recordv0.SchemaVersion()}, Action: recordv0.ActivityActionOpenScene, Timestamp: "when"},
		"no action":       {Header: recordv0.Header{SchemaVersion: recordv0.SchemaVersion()}, Timestamp: at.Format(time.RFC3339)},
	} {
		if name == "foreign version" {
			bad.SchemaVersion.Minor++
		}
		if _, err := encodeActivity(bad); err == nil {
			t.Errorf("%s: encode accepted it", name)
		}
	}
}
