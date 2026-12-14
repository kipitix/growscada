package restapi_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	projectv0 "github.com/kipitix/growscada/contract/project/v0"
	recordv0 "github.com/kipitix/growscada/contract/record/v0"
	runtimeapp "github.com/kipitix/growscada/internal/server/application/runtime"
	"github.com/kipitix/growscada/internal/server/interface/eventbus"
	"github.com/kipitix/growscada/internal/server/interface/restapi"
)

type sseEvent struct {
	event string
	id    string
	data  string
}

func openSSE(t *testing.T, url string, header map[string]string) (*http.Response, *bufio.Reader) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %d", url, resp.StatusCode)
	}
	br := bufio.NewReader(resp.Body)
	line, err := br.ReadString('\n')
	if err != nil || !strings.HasPrefix(line, ": connected") {
		t.Fatalf("expected connected comment, got %q %v", line, err)
	}
	if _, err := br.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	return resp, br
}

func readSSE(t *testing.T, br *bufio.Reader, timeout time.Duration) sseEvent {
	t.Helper()
	type result struct {
		ev  sseEvent
		err error
	}
	ch := make(chan result, 1)
	go func() {
		var ev sseEvent
		for {
			line, err := br.ReadString('\n')
			if err != nil {
				ch <- result{err: err}
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if line == "" {
				if ev.event != "" || ev.data != "" || ev.id != "" {
					ch <- result{ev: ev}
					return
				}
				continue
			}
			if strings.HasPrefix(line, ":") {
				continue
			}
			if value, ok := strings.CutPrefix(line, "event: "); ok {
				ev.event = value
			} else if value, ok := strings.CutPrefix(line, "id: "); ok {
				ev.id = value
			} else if value, ok := strings.CutPrefix(line, "data: "); ok {
				ev.data = value
			}
		}
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			t.Fatalf("read SSE: %v", r.err)
		}
		return r.ev
	case <-time.After(timeout):
		t.Fatal("no SSE message before deadline")
		return sseEvent{}
	}
}

type fakeActivityService struct {
	openCount int
	events    chan runtimeapp.PresenceEvent
	closed    chan string
}

func (f *fakeActivityService) Report(context.Context, uuid.UUID, runtimeapp.ReportActivityInput) (recordv0.Activity, bool, error) {
	return recordv0.Activity{}, false, nil
}
func (f *fakeActivityService) StateAt(context.Context, uuid.UUID, int64) (recordv0.ActivityState, error) {
	return recordv0.ActivityState{}, nil
}
func (f *fakeActivityService) Page(context.Context, uuid.UUID, time.Time, time.Time, int) ([]recordv0.Activity, error) {
	return nil, nil
}
func (f *fakeActivityService) OpenPresence(context.Context, uuid.UUID) (runtimeapp.PresenceSession, error) {
	f.openCount++
	if f.events == nil {
		f.events = make(chan runtimeapp.PresenceEvent, 8)
	}
	if f.closed == nil {
		f.closed = make(chan string, 8)
	}
	return runtimeapp.PresenceSession{ID: "s1", Events: f.events}, nil
}
func (f *fakeActivityService) ClosePresence(_ uuid.UUID, sessionID string) {
	if f.closed != nil {
		f.closed <- sessionID
	}
}
func (f *fakeActivityService) Reset(uuid.UUID) {}

func TestJournalEvents_WithoutPresenceCreatesNoSession(t *testing.T) {
	projectID := uuid.New()
	activity := &fakeActivityService{}
	journal := &fakeJournalService{position: 0}
	bus := eventbus.NewEventBus()
	router := restapi.NewRouter(restapi.Services{Journal: journal, Activity: activity}, bus, 100)
	srv := httptest.NewServer(router.ServeMux())
	defer srv.Close()
	defer router.Close()

	url := srv.URL + apiv0.PathPrefix + apiv0.ProjectPath(projectID.String()) + apiv0.JournalEventsPath
	resp, _ := openSSE(t, url, nil)
	resp.Body.Close()
	time.Sleep(50 * time.Millisecond)
	if activity.openCount != 0 {
		t.Errorf("a stream without presence opened %d sessions", activity.openCount)
	}

	// Any presence value other than 1, including an empty one, is invalid
	// input before the stream opens.
	for _, query := range []string{"?presence=2", "?presence=", "?presence=0"} {
		req, _ := http.NewRequest(http.MethodGet, url+query, nil)
		bad, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		bad.Body.Close()
		if bad.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", query, bad.StatusCode)
		}
		if ct := bad.Header.Get("Content-Type"); ct != "application/problem+json" {
			t.Errorf("%s Content-Type %q", query, ct)
		}
	}
}

// failingCatchUpJournal answers the first page read and fails the catch-up
// read inside the stream, after the response headers would have been written.
type failingCatchUpJournal struct {
	reads int
}

func (j *failingCatchUpJournal) Read(_ context.Context, _ uuid.UUID, _ int64, _ int) ([]recordv0.Entry, error) {
	j.reads++
	if j.reads == 1 {
		return nil, nil
	}
	return nil, errors.New("journal read failed")
}

func (j *failingCatchUpJournal) Position(context.Context, uuid.UUID) (int64, error) {
	return 0, nil
}

// TestJournalEvents_PresenceOpensAfterCatchUp: a stream whose initial catch-up
// fails creates no presence session, because the session opens after the
// catch-up so its snapshot matches the Journal position the client reached.
func TestJournalEvents_PresenceOpensAfterCatchUp(t *testing.T) {
	projectID := uuid.New()
	activity := &fakeActivityService{}
	journal := &failingCatchUpJournal{}
	bus := eventbus.NewEventBus()
	router := restapi.NewRouter(restapi.Services{Journal: journal, Activity: activity}, bus, 100)
	srv := httptest.NewServer(router.ServeMux())
	defer srv.Close()
	defer router.Close()

	url := srv.URL + apiv0.PathPrefix + apiv0.ProjectPath(projectID.String()) + apiv0.JournalEventsPath + "?from=0&presence=1"
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	_, _ = bufio.NewReader(resp.Body).ReadString('\n')
	time.Sleep(100 * time.Millisecond)
	if activity.openCount != 0 {
		t.Errorf("a failed catch-up opened %d presence sessions", activity.openCount)
	}
}

// TestJournalEvents_SendsHeartbeatComments: an idle live stream keeps its
// connection alive and detects a dead one with a heartbeat comment.
func TestJournalEvents_SendsHeartbeatComments(t *testing.T) {
	projectID := uuid.New()
	srv, _ := journalTestServer(t, &fakeJournalService{position: 3})
	resp, br := openJournalStream(t, srv, projectID, "", nil)
	defer resp.Body.Close()

	line := make(chan string, 1)
	go func() {
		text, _ := br.ReadString('\n')
		line <- text
	}()
	select {
	case text := <-line:
		if !strings.HasPrefix(text, ": heartbeat") {
			t.Errorf("expected a heartbeat comment, got %q", text)
		}
	case <-time.After(7 * time.Second):
		t.Fatal("no heartbeat comment on an idle live stream")
	}
}

func TestActivityAndPresence_ReportReadStatePageResetAndSessionEnd(t *testing.T) {
	cleanProjectsRest(t)
	services := newServices()
	router := services.router()
	ctx := context.Background()
	sceneID, widgetID := uuid.New(), uuid.New()

	// Deploy a document with a Scene and a Widget on Main through the Runtime
	// node, so a target exists in the Deployment in force.
	deployDeployment(t, services.deployments, projectv0.ProjectFile{
		Header: projectv0.Header{SchemaVersion: projectv0.SchemaVersion(), ProjectID: mainProject},
		Scenes: []projectv0.Scene{{
			ID: sceneID, Name: "Main", Width: 800, Height: 600,
			Widgets: []projectv0.Widget{{ID: widgetID, Name: "Gauge", TypeID: uuid.New(),
				Size: projectv0.Size{Width: 100, Height: 100}}},
		}},
	})
	srv := httptest.NewServer(router.ServeMux())
	t.Cleanup(func() { router.APIRouter.Close(); srv.Close() })
	streamURL := srv.URL + mainPath + apiv0.JournalEventsPath

	firstResp, firstBR := openSSE(t, streamURL+"?from=0&presence=1", nil)
	defer firstResp.Body.Close()
	// The initial Journal entry is unnamed with its id; the presence messages
	// that follow are named and carry no id.
	journalEntryMsg := readSSE(t, firstBR, 10*time.Second)
	if journalEntryMsg.event != "" || journalEntryMsg.id == "" {
		t.Fatalf("journal message: %+v", journalEntryMsg)
	}
	sessionMsg := readSSE(t, firstBR, 10*time.Second)
	if sessionMsg.event != apiv0.PresenceEventSession || sessionMsg.id != "" {
		t.Fatalf("session message: %+v", sessionMsg)
	}
	var session apiv0.PresenceSessionEvent
	if err := json.Unmarshal([]byte(sessionMsg.data), &session); err != nil || session.SessionID == "" {
		t.Fatalf("session payload %q: %v", sessionMsg.data, err)
	}
	snapshotMsg := readSSE(t, firstBR, 10*time.Second)
	if snapshotMsg.event != apiv0.PresenceEventSnapshot || snapshotMsg.id != "" {
		t.Fatalf("snapshot message: %+v", snapshotMsg)
	}
	var snapshot apiv0.PresenceSnapshotEvent
	if err := json.Unmarshal([]byte(snapshotMsg.data), &snapshot); err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Sessions) != 0 {
		t.Errorf("first snapshot: %+v", snapshot.Sessions)
	}

	// open_scene records and broadcasts to the sender.
	rec := serve(router, http.MethodPost, mainPath+apiv0.ActivityPath, apiv0.ReportActivityRequest{
		SessionID: session.SessionID, Author: "Ada", Action: recordv0.ActivityActionOpenScene, SceneID: sceneID,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST activity open_scene: %d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Content-Type") != "application/json" {
		t.Errorf("POST activity Content-Type %q", rec.Header().Get("Content-Type"))
	}
	var activity recordv0.Activity
	if err := json.Unmarshal(rec.Body.Bytes(), &activity); err != nil {
		t.Fatal(err)
	}
	if activity.Seq <= 0 || activity.Actor != "Ada" || activity.Action != recordv0.ActivityActionOpenScene || activity.SceneID != sceneID {
		t.Errorf("recorded activity: %+v", activity)
	}
	activityMsg := readSSE(t, firstBR, 10*time.Second)
	if activityMsg.event != apiv0.PresenceEventActivity || activityMsg.id != "" {
		t.Fatalf("activity message: %+v", activityMsg)
	}
	var presenceActivity apiv0.PresenceActivityEvent
	if err := json.Unmarshal([]byte(activityMsg.data), &presenceActivity); err != nil {
		t.Fatal(err)
	}
	if presenceActivity.SessionID != session.SessionID || presenceActivity.Activity.Seq != activity.Seq {
		t.Errorf("presence activity: %+v", presenceActivity)
	}

	// Repeating the same open_scene is a 204 no-op.
	rec = serve(router, http.MethodPost, mainPath+apiv0.ActivityPath, apiv0.ReportActivityRequest{
		SessionID: session.SessionID, Author: "Ada", Action: recordv0.ActivityActionOpenScene, SceneID: sceneID,
	})
	if rec.Code != http.StatusNoContent {
		t.Errorf("no-op POST activity: %d %s, want 204", rec.Code, rec.Body)
	}

	// A second session sees the first in its snapshot and receives its own
	// events too; its selection is broadcast to the first.
	secondResp, secondBR := openSSE(t, streamURL+"?presence=1", nil)
	defer secondResp.Body.Close()
	secondSessionMsg := readSSE(t, secondBR, 10*time.Second)
	if secondSessionMsg.event != apiv0.PresenceEventSession {
		t.Fatalf("second session message: %+v", secondSessionMsg)
	}
	var secondSession apiv0.PresenceSessionEvent
	_ = json.Unmarshal([]byte(secondSessionMsg.data), &secondSession)
	secondSnapshotMsg := readSSE(t, secondBR, 10*time.Second)
	if secondSnapshotMsg.event != apiv0.PresenceEventSnapshot {
		t.Fatalf("second snapshot message: %+v", secondSnapshotMsg)
	}
	var secondSnapshot apiv0.PresenceSnapshotEvent
	_ = json.Unmarshal([]byte(secondSnapshotMsg.data), &secondSnapshot)
	if len(secondSnapshot.Sessions) != 1 || secondSnapshot.Sessions[0].SceneID != sceneID || secondSnapshot.Sessions[0].Author != "Ada" {
		t.Errorf("second snapshot: %+v", secondSnapshot.Sessions)
	}
	rec = serve(router, http.MethodPost, mainPath+apiv0.ActivityPath, apiv0.ReportActivityRequest{
		SessionID: secondSession.SessionID, Author: "Bob", Action: recordv0.ActivityActionOpenScene, SceneID: sceneID,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST open_scene Bob: %d %s", rec.Code, rec.Body)
	}
	if ev := readSSE(t, secondBR, 10*time.Second); ev.event != apiv0.PresenceEventActivity {
		t.Fatalf("second session open_scene broadcast: %+v", ev)
	}
	if ev := readSSE(t, firstBR, 10*time.Second); ev.event != apiv0.PresenceEventActivity {
		t.Fatalf("first session Bob open_scene broadcast: %+v", ev)
	}
	rec = serve(router, http.MethodPost, mainPath+apiv0.ActivityPath, apiv0.ReportActivityRequest{
		SessionID: secondSession.SessionID, Author: "Bob", Action: recordv0.ActivityActionSelect, SceneID: sceneID, WidgetID: &widgetID,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST select: %d %s", rec.Code, rec.Body)
	}
	selectMsg := readSSE(t, secondBR, 10*time.Second)
	if selectMsg.event != apiv0.PresenceEventActivity || selectMsg.id != "" {
		t.Fatalf("select broadcast: %+v", selectMsg)
	}
	// The first session also receives Bob's event.
	if ev := readSSE(t, firstBR, 10*time.Second); ev.event != apiv0.PresenceEventActivity {
		t.Fatalf("first session select broadcast: %+v", ev)
	}

	// GET activity?at= returns the state; GET from/to returns the page.
	currentState := decodeBody[recordv0.ActivityState](t, serve(router, http.MethodGet, mainPath+apiv0.ActivityPath+"?at=999999", nil))
	if currentState.AtPosition <= 0 || len(currentState.Scenes) == 0 || len(currentState.Selections) == 0 {
		t.Errorf("activity state: %+v", currentState)
	}
	from := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
	to := time.Now().UTC().Add(time.Minute).Format(time.RFC3339)
	page := decodeBody[apiv0.ActivityPageResponse](t, serve(router, http.MethodGet,
		mainPath+apiv0.ActivityPath+"?from="+from+"&to="+to, nil))
	if len(page.Activities) != 3 {
		t.Errorf("activity page: %+v", page.Activities)
	}
	// Error shapes.
	for _, tc := range []struct {
		path string
		body any
		code int
	}{
		{apiv0.ActivityPath + "?from=" + to + "&to=" + from, nil, http.StatusBadRequest},
		{apiv0.ActivityPath + "?at=1&from=" + from, nil, http.StatusBadRequest},
		{apiv0.ActivityPath, nil, http.StatusBadRequest},
	} {
		rec := serve(router, http.MethodGet, mainPath+tc.path, tc.body)
		if rec.Code != tc.code {
			t.Errorf("GET %s: %d, want %d (%s)", tc.path, rec.Code, tc.code, rec.Body)
		}
	}
	rec = serve(router, http.MethodPost, mainPath+apiv0.ActivityPath, apiv0.ReportActivityRequest{
		SessionID: uuid.NewString(), Author: "Ada", Action: recordv0.ActivityActionOpenScene, SceneID: sceneID,
	})
	if rec.Code != http.StatusConflict {
		t.Errorf("dead session: %d, want 409", rec.Code)
	}
	rec = serve(router, http.MethodPost, mainPath+apiv0.ActivityPath, apiv0.ReportActivityRequest{
		SessionID: session.SessionID, Author: " ", Action: recordv0.ActivityActionHoverEnter, SceneID: sceneID,
	})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("empty author: %d, want 400", rec.Code)
	}
	// Project not found.
	missingProject := uuid.New()
	rec = serve(router, http.MethodPost, journalProjectPath(missingProject)+apiv0.ActivityPath, apiv0.ReportActivityRequest{
		SessionID: session.SessionID, Author: "Ada", Action: recordv0.ActivityActionOpenScene, SceneID: sceneID,
	})
	if rec.Code != http.StatusNotFound {
		t.Errorf("missing project: %d, want 404", rec.Code)
	}

	// A Deployment reset clears live presence and sends reset to both.
	services.activity.Reset(mainProject)
	for name, br := range map[string]*bufio.Reader{"first": firstBR, "second": secondBR} {
		if ev := readSSE(t, br, 10*time.Second); ev.event != apiv0.PresenceEventReset || ev.id != "" {
			t.Errorf("%s reset event: %+v", name, ev)
		}
	}
	// Closing the second session sends session_end to the first.
	secondResp.Body.Close()
	if ev := readSSE(t, firstBR, 10*time.Second); ev.event != apiv0.PresenceEventSessionEnd || ev.id != "" {
		t.Errorf("session_end event: %+v", ev)
	}
	// The stored rows remain after reset; state at a position still has them.
	rows, err := services.activity.Page(ctx, mainProject, time.Now().Add(-time.Minute), time.Now().Add(time.Minute), 100)
	if err != nil || len(rows) != 3 {
		t.Errorf("activities after reset: %+v err=%v", rows, err)
	}
}
