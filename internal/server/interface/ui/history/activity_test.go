package history

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	recordv0 "github.com/kipitix/growscada/contract/record/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/player"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

func TestSynthesizeActivityStateAppliesBoundaryTransitionsAndCaps(t *testing.T) {
	projectID := uuid.New()
	sceneID, widgetID := uuid.New(), uuid.New()
	start := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	entries := []recordv0.Entry{
		{Seq: 5, Type: recordv0.EntryTypeDeployment, Timestamp: start.Format(time.RFC3339)},
	}
	activity := func(seq, atPos int64, at time.Time, actor string, action recordv0.ActivityAction, widget *uuid.UUID) recordv0.Activity {
		return recordv0.Activity{
			Header: recordv0.Header{SchemaVersion: recordv0.SchemaVersion()},
			Seq:    seq, AtPosition: atPos, Timestamp: at.Format(time.RFC3339), ProjectID: projectID,
			Actor: actor, Action: action, SceneID: sceneID, WidgetID: widget,
		}
	}
	activities := []recordv0.Activity{
		activity(1, 4, start, "Old", recordv0.ActivityActionOpenScene, nil), // before deployment boundary
		activity(2, 5, start.Add(time.Second), "Ada", recordv0.ActivityActionOpenScene, nil),
		activity(3, 5, start.Add(2*time.Second), "Ada", recordv0.ActivityActionHoverEnter, &widgetID),
		activity(4, 6, start.Add(3*time.Second), "Bob", recordv0.ActivityActionSelect, &widgetID),
		activity(5, 6, start.Add(4*time.Second), "Bob", recordv0.ActivityActionOpenScene, nil),
	}
	// At +5s, Ada's scene and hover are active; Bob's old selection was cleared
	// by his open_scene the same second (same position 6).
	state := synthesizeActivityState(projectID, 6, start.Add(5*time.Second), entries, activities)
	if len(state.Scenes) != 2 {
		t.Fatalf("scenes %+v", state.Scenes)
	}
	for _, scene := range state.Scenes {
		if scene.Actor == "Old" {
			t.Errorf("activity before deployment survived: %+v", scene)
		}
	}
	if len(state.Hovers) != 1 || state.Hovers[0].Actor != "Ada" || state.Hovers[0].WidgetID == nil || *state.Hovers[0].WidgetID != widgetID {
		t.Errorf("hovers %+v", state.Hovers)
	}
	if len(state.Selections) != 0 {
		t.Errorf("open_scene did not clear selection: %+v", state.Selections)
	}
	// Hover expires after 10 s while scene lives for 5 min.
	state = synthesizeActivityState(projectID, 6, start.Add(13*time.Second), entries, activities)
	if len(state.Hovers) != 0 {
		t.Errorf("hover past cap: %+v", state.Hovers)
	}
	if len(state.Scenes) != 2 {
		t.Errorf("scene past 12s expired: %+v", state.Scenes)
	}
	// Scene expires after 5 min.
	state = synthesizeActivityState(projectID, 6, start.Add(5*time.Minute+6*time.Second), entries, activities)
	if len(state.Scenes) != 0 || len(state.Selections) != 0 || len(state.Hovers) != 0 {
		t.Errorf("everything past scene cap: %+v", state)
	}
}

func TestHistory_ActivityFiltersAndFeedRows(t *testing.T) {
	projectID := uuid.New()
	sceneID, widgetID := uuid.New(), uuid.New()
	start := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	entry := historyEntry(1, start)
	entry.ProjectID = projectID
	entry.Type = recordv0.EntryTypeDeployment
	entry.TagState = nil
	entry.Deployment = &recordv0.Deployment{Number: 1, Cause: recordv0.DeploymentCauseDeploy}
	_ = apiv0.SceneResponse{}
	h := &History{
		mounted: false, projectID: projectID,
		entries: []recordv0.Entry{entry}, cursor: 1, live: 1,
		activities: []recordv0.Activity{
			{Header: recordv0.Header{SchemaVersion: recordv0.SchemaVersion()}, Seq: 7, AtPosition: 1, Timestamp: start.Add(time.Second).Format(time.RFC3339), ProjectID: projectID, Actor: "Ada", Action: recordv0.ActivityActionOpenScene, SceneID: sceneID},
			{Header: recordv0.Header{SchemaVersion: recordv0.SchemaVersion()}, Seq: 8, AtPosition: 1, Timestamp: start.Add(2 * time.Second).Format(time.RFC3339), ProjectID: projectID, Actor: "Bob", Action: recordv0.ActivityActionSelect, SceneID: sceneID, WidgetID: &widgetID},
		},
		activityState: recordv0.ActivityState{
			Header: recordv0.Header{SchemaVersion: recordv0.SchemaVersion()}, ProjectID: projectID, AtPosition: 1,
			Scenes:     []recordv0.ActivityTarget{{Actor: "Ada", SceneID: sceneID}},
			Selections: []recordv0.ActivityTarget{{Actor: "Bob", SceneID: sceneID, WidgetID: &widgetID}},
		},
	}
	h.feedFilterAction = recordv0.ActivityActionSelect
	filtered := h.filteredActivities(player.View{})
	if len(filtered) != 1 || filtered[0].Actor != "Bob" {
		t.Errorf("action filter: %+v", filtered)
	}
	if entries := h.filteredJournalEntries(player.View{}); len(entries) != 0 {
		t.Errorf("action filter kept journal entries: %+v", entries)
	}
	h.feedFilterAction = ""
	h.journalFilterKind = recordv0.EntryTypeDeployment
	if got := h.filteredActivities(player.View{}); len(got) != 0 {
		t.Errorf("journal kind filter kept activities: %+v", got)
	}
	if entries := h.filteredJournalEntries(player.View{}); len(entries) != 1 {
		t.Errorf("journal kind filter kept %d entries, want 1", len(entries))
	}
	h.journalFilterKind = ""
	h.activityFilterAuthor = "ada"
	filtered = h.filteredActivities(player.View{})
	if len(filtered) != 1 || filtered[0].Actor != "Ada" {
		t.Errorf("author filter: %+v", filtered)
	}
	if entries := h.filteredJournalEntries(player.View{}); len(entries) != 0 {
		t.Errorf("author filter kept journal entries: %+v", entries)
	}
	h.activityFilterAuthor = ""
	h.activityFilterScene = uuid.New()
	if got := h.filteredActivities(player.View{}); len(got) != 0 {
		t.Errorf("scene filter kept %+v", got)
	}
	if entries := h.filteredJournalEntries(player.View{}); len(entries) != 0 {
		t.Errorf("scene filter kept journal entries: %+v", entries)
	}
	h.activityFilterScene = uuid.Nil
	h.feedMode = "actions"
	rows := h.renderFeedRows(player.View{})
	if len(rows) != 2 {
		t.Fatalf("actions feed rows = %d", len(rows))
	}
	html := app.HTMLString(rows[0])
	if !strings.Contains(html, `data-activity-seq="7"`) || !strings.Contains(html, "Ada") {
		t.Errorf("activity row: %s", html)
	}
	h.feedMode = "both"
	combined := h.renderFeedRows(player.View{})
	if len(combined) != 3 {
		t.Errorf("both feed rows = %d, want journal + 2 activities", len(combined))
	}
	h.feedMode = "journal"
	if rows := h.renderFeedRows(player.View{}); len(rows) != 1 {
		t.Errorf("journal feed rows = %d, want 1", len(rows))
	}
}

func TestHistory_OverlaysSceneAuthorsAndOpenSceneClick(t *testing.T) {
	projectID, sceneID, widgetID := uuid.New(), uuid.New(), uuid.New()
	h := &History{
		projectID: projectID, selectedSceneID: uuid.Nil,
		activityState: recordv0.ActivityState{
			Scenes:     []recordv0.ActivityTarget{{Actor: "Ada", SceneID: sceneID}},
			Hovers:     []recordv0.ActivityTarget{{Actor: "Bob", SceneID: sceneID, WidgetID: &widgetID}},
			Selections: []recordv0.ActivityTarget{{Actor: "Cy", SceneID: sceneID, WidgetID: &widgetID}},
		},
	}
	if got := uiutil.PresenceSummary(h.activitySceneAuthors(sceneID)); got != "Ada" {
		t.Errorf("scene authors = %q", got)
	}
	overlays, _ := h.activityOverlays(sceneID)
	highlight := overlays[widgetID]
	if uiutil.PresenceSummary(highlight.Hovers) != "Bob" || uiutil.PresenceSummary(highlight.Selections) != "Cy" {
		t.Errorf("history overlay = %+v", highlight)
	}
	// An open_scene row remembers the Scene to switch to once the seek lands.
	open := recordv0.Activity{Seq: 1, AtPosition: 0, Actor: "Ada", Action: recordv0.ActivityActionOpenScene, SceneID: sceneID}
	h.seekToActivity(open)
	if h.pendingScene != sceneID {
		t.Errorf("pending scene = %s, want %s", h.pendingScene, sceneID)
	}
}

func TestHistory_DeploymentNumberAtCursor(t *testing.T) {
	entries := []recordv0.Entry{
		{Seq: 2, Type: recordv0.EntryTypeDeployment, Deployment: &recordv0.Deployment{Number: 1}},
		{Seq: 3, Type: recordv0.EntryTypeTagState},
		{Seq: 5, Type: recordv0.EntryTypeDeployment, Deployment: &recordv0.Deployment{Number: 2}},
	}
	if got := deploymentNumberAt(entries, 1); got != 0 {
		t.Errorf("before the first deployment: %d", got)
	}
	if got := deploymentNumberAt(entries, 2); got != 1 {
		t.Errorf("at the first deployment: %d", got)
	}
	if got := deploymentNumberAt(entries, 4); got != 1 {
		t.Errorf("after the first deployment: %d", got)
	}
	if got := deploymentNumberAt(entries, 5); got != 2 {
		t.Errorf("at the second deployment: %d", got)
	}
}
