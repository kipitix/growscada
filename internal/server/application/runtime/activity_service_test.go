package runtime_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	projectv0 "github.com/kipitix/growscada/contract/project/v0"
	recordv0 "github.com/kipitix/growscada/contract/record/v0"
	runtimeapp "github.com/kipitix/growscada/internal/server/application/runtime"
	"github.com/kipitix/growscada/internal/server/domain/project"
)

type fakeActivities struct {
	mu        sync.Mutex
	rows      []recordv0.Activity
	nextSeq   int64
	stateRows []recordv0.Activity
	stateTime time.Time
	stateHas  bool
	stateErr  error
	insertErr error
	pageErr   error
	lastLimit int
	lastFrom  time.Time
	lastTo    time.Time
}

func (f *fakeActivities) Insert(_ context.Context, activity recordv0.Activity) (recordv0.Activity, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.insertErr != nil {
		return recordv0.Activity{}, f.insertErr
	}
	f.nextSeq++
	activity.Seq = f.nextSeq
	f.rows = append(f.rows, activity)
	return activity, nil
}

func (f *fakeActivities) StateAt(_ context.Context, _ uuid.UUID, _ int64) ([]recordv0.Activity, time.Time, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stateRows, f.stateTime, f.stateHas, f.stateErr
}

func (f *fakeActivities) Page(_ context.Context, _ uuid.UUID, from, to time.Time, limit int) ([]recordv0.Activity, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastFrom, f.lastTo, f.lastLimit = from, to, limit
	if f.pageErr != nil {
		return nil, f.pageErr
	}
	out := make([]recordv0.Activity, 0, limit)
	for _, row := range f.rows {
		at, _ := time.Parse(time.RFC3339, row.Timestamp)
		if at.Before(from) || at.After(to) {
			continue
		}
		out = append(out, row)
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

type fakeActivityJournal struct {
	position int64
	err      error
}

func (f fakeActivityJournal) Position(context.Context, uuid.UUID) (int64, error) {
	return f.position, f.err
}

type fakeActivityDeployments struct {
	deployment runtimeapp.Deployment
	deployed   bool
	err        error
}

func (f fakeActivityDeployments) FindCurrent(context.Context, uuid.UUID) (runtimeapp.Deployment, bool, error) {
	return f.deployment, f.deployed, f.err
}

func activityDeployment(sceneID, widgetID uuid.UUID) runtimeapp.Deployment {
	return runtimeapp.Deployment{Number: 1, Content: projectv0.ProjectFile{
		Scenes: []projectv0.Scene{{ID: sceneID, Widgets: []projectv0.Widget{{ID: widgetID}}}},
	}}
}

func activityFixture() (uuid.UUID, uuid.UUID, uuid.UUID, runtimeapp.ActivityService, *fakeActivities, *fakeActivityJournal, *fakeActivityDeployments) {
	projectID, sceneID, widgetID := uuid.New(), uuid.New(), uuid.New()
	repo := &fakeActivities{}
	journal := &fakeActivityJournal{position: 10}
	deployments := &fakeActivityDeployments{deployed: true, deployment: activityDeployment(sceneID, widgetID)}
	service := runtimeapp.NewActivityService(repo, journal, deployments)
	return projectID, sceneID, widgetID, service, repo, journal, deployments
}

func openActivitySession(t *testing.T, service runtimeapp.ActivityService, projectID uuid.UUID) runtimeapp.PresenceSession {
	t.Helper()
	session, err := service.OpenPresence(context.Background(), projectID)
	if err != nil {
		t.Fatalf("OpenPresence: %v", err)
	}
	return session
}

func report(t *testing.T, service runtimeapp.ActivityService, projectID uuid.UUID, sessionID, author string, action recordv0.ActivityAction, sceneID uuid.UUID, widgetID *uuid.UUID) (recordv0.Activity, bool) {
	t.Helper()
	activity, recorded, err := service.Report(context.Background(), projectID, runtimeapp.ReportActivityInput{
		SessionID: sessionID, Author: author, Action: action, SceneID: sceneID, WidgetID: widgetID,
	})
	if err != nil {
		t.Fatalf("Report(%s): %v", action, err)
	}
	return activity, recorded
}

func TestActivityService_StateMachineTransitionsAndNoOps(t *testing.T) {
	projectID, sceneID, widgetID, service, repo, _, deployments := activityFixture()
	session := openActivitySession(t, service, projectID)
	sid := session.ID
	ctx := context.Background()

	// open_scene starts the Scene and is recorded.
	first, recorded := report(t, service, projectID, sid, " Ada ", recordv0.ActivityActionOpenScene, sceneID, nil)
	if !recorded || first.Seq != 1 || first.Actor != "Ada" || first.AtPosition != 10 || first.SceneID != sceneID || first.WidgetID != nil {
		t.Fatalf("first open_scene = %+v recorded=%v", first, recorded)
	}
	// Repeating open_scene on the same target is a no-op.
	if _, recorded := report(t, service, projectID, sid, "Ada", recordv0.ActivityActionOpenScene, sceneID, nil); recorded {
		t.Error("repeated open_scene was recorded")
	}
	// hover_enter widget, then repeating it is a no-op, then hover_leave clears.
	if _, recorded := report(t, service, projectID, sid, "Ada", recordv0.ActivityActionHoverEnter, sceneID, &widgetID); !recorded {
		t.Error("hover_enter was not recorded")
	}
	if _, recorded := report(t, service, projectID, sid, "Ada", recordv0.ActivityActionHoverEnter, sceneID, &widgetID); recorded {
		t.Error("repeated hover_enter was recorded")
	}
	if _, recorded := report(t, service, projectID, sid, "Ada", recordv0.ActivityActionHoverLeave, sceneID, &widgetID); !recorded {
		t.Error("hover_leave was not recorded")
	}
	if _, recorded := report(t, service, projectID, sid, "Ada", recordv0.ActivityActionHoverLeave, sceneID, &widgetID); recorded {
		t.Error("hover_leave of no hover was recorded")
	}
	// hover_enter replaces hover_enter without an explicit leave.
	otherWidget := uuid.New()
	deployments.deployment.Content.Scenes[0].Widgets = append(deployments.deployment.Content.Scenes[0].Widgets, projectv0.Widget{ID: otherWidget})
	if _, recorded := report(t, service, projectID, sid, "Ada", recordv0.ActivityActionHoverEnter, sceneID, &widgetID); !recorded {
		t.Error("hover_enter before replacement not recorded")
	}
	if _, recorded := report(t, service, projectID, sid, "Ada", recordv0.ActivityActionHoverEnter, sceneID, &otherWidget); !recorded {
		t.Error("hover replacement not recorded")
	}
	// Scene hover has nil widget.
	if _, recorded := report(t, service, projectID, sid, "Ada", recordv0.ActivityActionHoverEnter, sceneID, nil); !recorded {
		t.Error("scene hover_enter not recorded")
	}
	// select/deselect.
	if _, recorded := report(t, service, projectID, sid, "Ada", recordv0.ActivityActionSelect, sceneID, &widgetID); !recorded {
		t.Error("select not recorded")
	}
	if _, recorded := report(t, service, projectID, sid, "Ada", recordv0.ActivityActionSelect, sceneID, &widgetID); recorded {
		t.Error("repeated select recorded")
	}
	if _, recorded := report(t, service, projectID, sid, "Ada", recordv0.ActivityActionDeselect, sceneID, &otherWidget); recorded {
		t.Error("deselect of another widget recorded")
	}
	if _, recorded := report(t, service, projectID, sid, "Ada", recordv0.ActivityActionDeselect, sceneID, &widgetID); !recorded {
		t.Error("deselect not recorded")
	}
	// open_scene to a second Scene clears hover and selection.
	secondScene := uuid.New()
	deployments.deployment.Content.Scenes = append(deployments.deployment.Content.Scenes, projectv0.Scene{ID: secondScene, Widgets: []projectv0.Widget{{ID: widgetID}}})
	if _, recorded := report(t, service, projectID, sid, "Ada", recordv0.ActivityActionHoverEnter, sceneID, &widgetID); !recorded {
		t.Error("hover before scene change not recorded")
	}
	if _, recorded := report(t, service, projectID, sid, "Ada", recordv0.ActivityActionSelect, sceneID, &widgetID); !recorded {
		t.Error("select before scene change not recorded")
	}
	if _, recorded := report(t, service, projectID, sid, "Ada", recordv0.ActivityActionOpenScene, secondScene, nil); !recorded {
		t.Error("open second scene not recorded")
	}
	// hover on the old Scene is now stale, not a no-op.
	_, _, err := service.Report(ctx, projectID, runtimeapp.ReportActivityInput{
		SessionID: sid, Author: "Ada", Action: recordv0.ActivityActionHoverEnter, SceneID: sceneID, WidgetID: nil,
	})
	if !errors.Is(err, runtimeapp.ErrStaleTarget) {
		t.Errorf("hover on old scene: %v, want ErrStaleTarget", err)
	}
	// hover_leave on the old Scene is a no-op (target does not match current scene).
	if _, recorded := report(t, service, projectID, sid, "Ada", recordv0.ActivityActionHoverLeave, sceneID, nil); recorded {
		t.Error("hover_leave on old scene recorded")
	}
	// Stored sequence is contiguous.
	for i, row := range repo.rows {
		if row.Seq != int64(i+1) {
			t.Errorf("row %d seq %d", i, row.Seq)
		}
	}
}

func TestActivityService_RejectsBadInputSessionsAndTargets(t *testing.T) {
	projectID, sceneID, widgetID, service, _, journal, deployments := activityFixture()
	session := openActivitySession(t, service, projectID)
	ctx := context.Background()

	base := runtimeapp.ReportActivityInput{SessionID: session.ID, Author: "Ada", Action: recordv0.ActivityActionOpenScene, SceneID: sceneID}
	if _, _, err := service.Report(ctx, projectID, runtimeapp.ReportActivityInput{SessionID: session.ID, Author: " ", Action: recordv0.ActivityActionOpenScene, SceneID: sceneID}); !errors.Is(err, runtimeapp.ErrInvalidInput) {
		t.Errorf("empty author: %v", err)
	}
	if _, _, err := service.Report(ctx, projectID, runtimeapp.ReportActivityInput{SessionID: session.ID, Author: "Ada", Action: "jump", SceneID: sceneID}); !errors.Is(err, runtimeapp.ErrInvalidInput) {
		t.Errorf("bad action: %v", err)
	}
	selectMissingWidget := base
	selectMissingWidget.Action = recordv0.ActivityActionSelect
	if _, _, err := service.Report(ctx, projectID, selectMissingWidget); !errors.Is(err, runtimeapp.ErrInvalidInput) {
		t.Errorf("select without widget: %v", err)
	}
	openWithWidget := base
	openWithWidget.WidgetID = &widgetID
	if _, _, err := service.Report(ctx, projectID, openWithWidget); !errors.Is(err, runtimeapp.ErrInvalidInput) {
		t.Errorf("open_scene with widget: %v", err)
	}
	dead := base
	dead.SessionID = uuid.NewString()
	if _, _, err := service.Report(ctx, projectID, dead); !errors.Is(err, runtimeapp.ErrPresenceSessionExpired) {
		t.Errorf("unknown session: %v", err)
	}
	// A session of another Project is not this Project's.
	otherSession := openActivitySession(t, service, uuid.New())
	other := base
	other.SessionID = otherSession.ID
	if _, _, err := service.Report(ctx, projectID, other); !errors.Is(err, runtimeapp.ErrPresenceSessionExpired) {
		t.Errorf("foreign session: %v", err)
	}
	// Undeployed project.
	deployments.deployed = false
	if _, _, err := service.Report(ctx, projectID, base); !errors.Is(err, runtimeapp.ErrProjectNotDeployed) {
		t.Errorf("undeployed: %v", err)
	}
	deployments.deployed = true
	// Missing scene and foreign widget are stale targets.
	missingScene := base
	missingScene.SceneID = uuid.New()
	if _, _, err := service.Report(ctx, projectID, missingScene); !errors.Is(err, runtimeapp.ErrStaleTarget) {
		t.Errorf("missing scene: %v", err)
	}
	missingWidget := base
	missingWidget.Action = recordv0.ActivityActionHoverEnter
	badWidget := uuid.New()
	missingWidget.WidgetID = &badWidget
	if _, _, err := service.Report(ctx, projectID, missingWidget); !errors.Is(err, runtimeapp.ErrStaleTarget) {
		t.Errorf("foreign widget: %v", err)
	}
	// hover/select before open_scene: scene does not match the session's zero scene.
	beforeOpen := base
	beforeOpen.Action = recordv0.ActivityActionHoverEnter
	if _, _, err := service.Report(ctx, projectID, beforeOpen); !errors.Is(err, runtimeapp.ErrStaleTarget) {
		t.Errorf("hover before open_scene: %v", err)
	}
	// Project not live comes from the Journal position.
	journal.err = project.ErrProjectNotFound
	if _, _, err := service.Report(ctx, projectID, base); !errors.Is(err, project.ErrProjectNotFound) {
		t.Errorf("missing project: %v", err)
	}
	journal.err = nil
	// After closing the session it is expired.
	service.ClosePresence(projectID, session.ID)
	if _, _, err := service.Report(ctx, projectID, base); !errors.Is(err, runtimeapp.ErrPresenceSessionExpired) {
		t.Errorf("closed session: %v", err)
	}
}

func TestActivityService_PresenceSnapshotBroadcastsResetAndSessionEnd(t *testing.T) {
	projectID, sceneID, widgetID, service, _, _, _ := activityFixture()
	first := openActivitySession(t, service, projectID)
	if len(first.Snapshot) != 0 {
		t.Fatalf("snapshot of the first session: %+v", first.Snapshot)
	}
	if _, recorded := report(t, service, projectID, first.ID, "Ada", recordv0.ActivityActionOpenScene, sceneID, nil); !recorded {
		t.Fatal("open_scene not recorded")
	}
	if _, recorded := report(t, service, projectID, first.ID, "Ada", recordv0.ActivityActionSelect, sceneID, &widgetID); !recorded {
		t.Fatal("select not recorded")
	}
	// The activity events were broadcast to the sender too.
	for i := 0; i < 2; i++ {
		ev := <-first.Events
		if ev.Kind != runtimeapp.PresenceEventActivityKind || ev.SessionID != first.ID || ev.Activity == nil {
			t.Errorf("event %d of the sender: %+v", i, ev)
		}
	}

	second := openActivitySession(t, service, projectID)
	if len(second.Snapshot) != 1 {
		t.Fatalf("snapshot of the second session: %+v", second.Snapshot)
	}
	state := second.Snapshot[0]
	if state.SessionID != first.ID || state.Author != "Ada" || state.SceneID != sceneID || state.Selection == nil || state.Selection.WidgetID == nil || *state.Selection.WidgetID != widgetID {
		t.Errorf("snapshot state: %+v", state)
	}

	// Reset clears the state and tells every session; the snapshot after reset is empty.
	service.Reset(projectID)
	for name, session := range map[string]runtimeapp.PresenceSession{"first": first, "second": second} {
		ev := <-session.Events
		if ev.Kind != runtimeapp.PresenceEventResetKind {
			t.Errorf("%s event after reset: %+v", name, ev)
		}
	}
	third := openActivitySession(t, service, projectID)
	if len(third.Snapshot) != 0 {
		t.Errorf("snapshot after reset: %+v", third.Snapshot)
	}

	// Closing one session broadcasts session_end to the others, not to itself.
	service.ClosePresence(projectID, first.ID)
	if ev := <-second.Events; ev.Kind != runtimeapp.PresenceEventSessionEndKind || ev.SessionID != first.ID {
		t.Errorf("session_end: %+v", ev)
	}
	if _, ok := <-first.Events; ok {
		t.Error("the closed session's channel is still open")
	}
	_ = third
}

func TestActivityService_SlowClientIsDropped(t *testing.T) {
	projectID, sceneID, _, service, _, _, _ := activityFixture()
	slow := openActivitySession(t, service, projectID)
	fast := openActivitySession(t, service, projectID)
	if _, recorded := report(t, service, projectID, fast.ID, "Ada", recordv0.ActivityActionOpenScene, sceneID, nil); !recorded {
		t.Fatal("open_scene not recorded")
	}
	// Both sessions received the one activity; leave slow's buffer unread and
	// broadcast resets until its channel overflows and the server drops it.
	for i := 0; i < 80; i++ {
		service.Reset(projectID)
	}
	dropped := false
	for i := 0; i < 200; i++ {
		select {
		case _, ok := <-slow.Events:
			if !ok {
				dropped = true
				i = 1000
			}
		case <-time.After(time.Second):
			i = 1000
		}
	}
	if !dropped {
		t.Error("a slow client was not dropped")
	}
	service.ClosePresence(projectID, slow.ID)
	service.ClosePresence(projectID, fast.ID)
}

func TestActivityService_StateAtComputesBoundaryCapsAndClamps(t *testing.T) {
	projectID, sceneID, widgetID := uuid.New(), uuid.New(), uuid.New()
	repo := &fakeActivities{}
	journal := &fakeActivityJournal{position: 50}
	service := runtimeapp.NewActivityService(repo, journal, fakeActivityDeployments{})
	base := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	mk := func(seq int64, actor string, action recordv0.ActivityAction, at time.Time, widget *uuid.UUID) recordv0.Activity {
		return recordv0.Activity{Header: recordv0.Header{SchemaVersion: recordv0.SchemaVersion()}, Seq: seq, AtPosition: 20, Timestamp: at.UTC().Format(time.RFC3339), ProjectID: projectID, Actor: actor, Action: action, SceneID: sceneID, WidgetID: widget}
	}
	repo.stateRows = []recordv0.Activity{
		mk(1, "Ada", recordv0.ActivityActionOpenScene, base, nil),
		mk(2, "Ada", recordv0.ActivityActionHoverEnter, base.Add(2*time.Second), &widgetID),
		mk(3, "Bob", recordv0.ActivityActionOpenScene, base.Add(3*time.Second), nil),
		mk(4, "Bob", recordv0.ActivityActionSelect, base.Add(4*time.Second), &widgetID),
		mk(5, "Ada", recordv0.ActivityActionHoverLeave, base.Add(5*time.Second), &widgetID),
	}
	repo.stateTime, repo.stateHas = base.Add(10*time.Second), true

	state, err := service.StateAt(context.Background(), projectID, 1000)
	if err != nil {
		t.Fatalf("StateAt: %v", err)
	}
	if state.AtPosition != 50 || state.SchemaVersion != recordv0.SchemaVersion() {
		t.Errorf("state header/position: %+v", state)
	}
	if len(state.Scenes) != 2 || len(state.Hovers) != 0 || len(state.Selections) != 1 {
		t.Fatalf("state: scenes=%+v hovers=%+v selections=%+v", state.Scenes, state.Hovers, state.Selections)
	}
	if state.Selections[0].Actor != "Bob" || state.Selections[0].WidgetID == nil || *state.Selections[0].WidgetID != widgetID {
		t.Errorf("selection: %+v", state.Selections[0])
	}
	// Negative is invalid input.
	if _, err := service.StateAt(context.Background(), projectID, -1); !errors.Is(err, runtimeapp.ErrInvalidInput) {
		t.Errorf("negative at: %v", err)
	}
	// No Journal time means no active state.
	repo.stateHas = false
	state, err = service.StateAt(context.Background(), projectID, 12)
	if err != nil || len(state.Scenes) != 0 || len(state.Hovers) != 0 || len(state.Selections) != 0 {
		t.Errorf("no journal time: %+v err=%v", state, err)
	}
}

func TestActivityService_StateAtAppliesDisplayCaps(t *testing.T) {
	projectID, sceneID, widgetID := uuid.New(), uuid.New(), uuid.New()
	repo := &fakeActivities{}
	journal := &fakeActivityJournal{position: 10}
	service := runtimeapp.NewActivityService(repo, journal, fakeActivityDeployments{})
	start := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	entry := func(seq int64, action recordv0.ActivityAction, at time.Time, widget *uuid.UUID) recordv0.Activity {
		return recordv0.Activity{Header: recordv0.Header{SchemaVersion: recordv0.SchemaVersion()}, Seq: seq, Timestamp: at.Format(time.RFC3339), ProjectID: projectID, Actor: "Ada", Action: action, SceneID: sceneID, WidgetID: widget}
	}
	repo.stateRows = []recordv0.Activity{
		entry(1, recordv0.ActivityActionOpenScene, start, nil),
		entry(2, recordv0.ActivityActionHoverEnter, start, &widgetID),
		entry(3, recordv0.ActivityActionSelect, start, &widgetID),
	}
	// Just past the hover cap but within the selection cap.
	repo.stateTime, repo.stateHas = start.Add(11*time.Second), true
	state, err := service.StateAt(context.Background(), projectID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Hovers) != 0 {
		t.Errorf("hover past 10s: %+v", state.Hovers)
	}
	if len(state.Scenes) != 1 || len(state.Selections) != 1 {
		t.Errorf("scene/selection within 5m: %+v / %+v", state.Scenes, state.Selections)
	}
	// Past the selection cap too.
	repo.stateTime = start.Add(5*time.Minute + time.Second)
	state, err = service.StateAt(context.Background(), projectID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Scenes) != 0 || len(state.Selections) != 0 || len(state.Hovers) != 0 {
		t.Errorf("everything past cap: %+v", state)
	}
}

func TestActivityService_PageValidationAndOrder(t *testing.T) {
	projectID, sceneID, _, service, repo, journal, _ := activityFixture()
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	// fake time is not injectable from here; use real now near time.Now.
	_ = now
	session := openActivitySession(t, service, projectID)
	if _, recorded := report(t, service, projectID, session.ID, "Ada", recordv0.ActivityActionOpenScene, sceneID, nil); !recorded {
		t.Fatal("open_scene not recorded")
	}
	from := time.Now().Add(-time.Hour)
	to := time.Now().Add(time.Minute)
	rows, err := service.Page(context.Background(), projectID, from, to, 100)
	if err != nil {
		t.Fatalf("Page: %v", err)
	}
	if len(rows) != 1 || rows[0].Action != recordv0.ActivityActionOpenScene {
		t.Errorf("page: %+v", rows)
	}
	if repo.lastLimit != 100 || !repo.lastFrom.Equal(from) || !repo.lastTo.Equal(to) {
		t.Errorf("repo got limit=%d from=%s to=%s", repo.lastLimit, repo.lastFrom, repo.lastTo)
	}
	// to defaults to now and from in the future or >= to is invalid_period.
	if _, err := service.Page(context.Background(), projectID, time.Now().Add(time.Hour), time.Time{}, 100); !errors.Is(err, runtimeapp.ErrInvalidPeriod) {
		t.Errorf("future from: %v", err)
	}
	if _, err := service.Page(context.Background(), projectID, to, from, 100); !errors.Is(err, runtimeapp.ErrInvalidPeriod) {
		t.Errorf("from after to: %v", err)
	}
	if _, err := service.Page(context.Background(), projectID, from, to, 0); !errors.Is(err, runtimeapp.ErrInvalidInput) {
		t.Errorf("limit 0: %v", err)
	}
	if _, err := service.Page(context.Background(), projectID, time.Time{}, to, 100); !errors.Is(err, runtimeapp.ErrInvalidInput) {
		t.Errorf("missing from: %v", err)
	}
	journal.err = project.ErrProjectNotFound
	if _, err := service.Page(context.Background(), projectID, from, to, 100); !errors.Is(err, project.ErrProjectNotFound) {
		t.Errorf("missing project: %v", err)
	}
	_ = projectID
}
