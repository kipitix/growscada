package apiclient_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"github.com/kipitix/growscada/contract"
	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
)

// testProject is the project whose content the tests ask for; the fake
// servers answer whatever path they are asked.
var testProject = uuid.MustParse("b0000000-0000-4000-8000-000000000001")

func TestFindTagByName_ServerIgnoringNameFilter_MatchesByName(t *testing.T) {
	// A server that predates ?name= returns every tag.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"tags":[
			{"id":"00000000-0000-0000-0000-000000000001","name":"other","type":"integer"},
			{"id":"00000000-0000-0000-0000-000000000002","name":"wanted","type":"boolean"}]}`))
	}))
	defer srv.Close()
	client := apiclient.New(srv.URL, srv.Client())

	found, ok, err := client.Project(testProject).FindTagByName(context.Background(), "wanted")
	if err != nil || !ok || found.Name != "wanted" {
		t.Errorf("wanted: got %+v, %v, %v", found, ok, err)
	}

	_, ok, err = client.Project(testProject).FindTagByName(context.Background(), "missing")
	if err != nil || ok {
		t.Errorf("missing: expected not found, got ok=%v err=%v", ok, err)
	}
}

func TestListTags_WrongServer404_ErrorNamesRequest(t *testing.T) {
	// a server URL pointing at something that is not the GrowSCADA API: the 404
	// must say which request failed, not just "not found".
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	client := apiclient.New(srv.URL, srv.Client())

	_, err := client.Project(testProject).ListTags(context.Background())

	want := "GET " + srv.URL + "/api/v0/projects/" + testProject.String() + "/tags: 404 Not Found"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("error: got %v, want it to contain %q", err, want)
	}
}

// Only a request with a body states the SchemaVersion: the server reads it
// only when decoding a body, and on a GET from a browser the custom header
// would cost a CORS preflight.
func TestRequests_StateSchemaVersionOnlyWithBody(t *testing.T) {
	got := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, apiv0.PathPrefix+"/") {
			t.Errorf("%s %s: want a path under %s", r.Method, r.URL.Path, apiv0.PathPrefix)
		}
		got[r.Method] = r.Header.Get(contract.SchemaVersionHeader)
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodPost:
			w.WriteHeader(http.StatusCreated)
			w.Write([]byte(`{"id":"00000000-0000-0000-0000-000000000001"}`))
		case http.MethodPatch:
			w.Write([]byte(`{"version":2}`))
		case http.MethodDelete:
			w.Write([]byte(`{}`))
		default:
			w.Write([]byte(`{"tags":[]}`))
		}
	}))
	defer srv.Close()
	client := apiclient.New(srv.URL, srv.Client())
	ctx := context.Background()

	if _, err := client.Project(testProject).ListTags(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Project(testProject).CreateTag(ctx, apiv0.CreateTagRequest{Name: "t", Type: "integer"}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Project(testProject).SetTagValue(ctx, uuid.New(), "1", "good"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Project(testProject).DeleteTag(ctx, uuid.New(), 1); err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		http.MethodGet:    "",
		http.MethodDelete: "",
		http.MethodPost:   apiv0.SchemaVersion().String(),
		http.MethodPatch:  apiv0.SchemaVersion().String(),
	}
	for method, v := range want {
		if got[method] != v {
			t.Errorf("%s: %s = %q, want %q", method, contract.SchemaVersionHeader, got[method], v)
		}
	}
}

// TestProjectFiles_DownloadOpenAndDeploy: the client downloads a document as
// bytes with the filename the server gives it, opens one with the Version in
// the query, and deploys one; a refused file's problems are in the Problem
// (ADR 0018).
func TestProjectFiles_DownloadOpenAndDeploy(t *testing.T) {
	document := []byte(`{"schema_version":"0.2","project_id":"` + testProject.String() + `"}`)
	var opened, deployed []byte
	var openQuery, deployPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/projectfile") && !strings.Contains(r.URL.Path, "/deployments/"):
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Disposition", `attachment; filename="Main-draft.json"`)
			w.Write(document)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/projectfile"):
			opened, _ = io.ReadAll(r.Body)
			openQuery = r.URL.RawQuery
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"version":8}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/projectfile/deploy"):
			deployed, _ = io.ReadAll(r.Body)
			deployPath = r.URL.Path
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			w.Write([]byte(`{"number":3,"deployed_at":"2026-11-05T10:00:00Z"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	client := apiclient.New(srv.URL, srv.Client())
	project := client.Project(testProject)
	ctx := context.Background()

	download, err := project.DraftProjectFile(ctx)
	if err != nil {
		t.Fatalf("DraftProjectFile: %v", err)
	}
	if !reflect.DeepEqual(download.Data, document) || download.Filename != "Main-draft.json" {
		t.Errorf("download %+v, want the document and its filename", download)
	}
	if _, err := project.DeploymentProjectFile(ctx, 2); !errors.Is(err, apiclient.ErrNotFound) {
		t.Errorf("a missing deployment's file: %v, want ErrNotFound", err)
	}

	state, err := project.OpenProjectFile(ctx, 7, document)
	if err != nil || state.Version != 8 {
		t.Fatalf("OpenProjectFile = %+v, %v", state, err)
	}
	if openQuery != "version=7" || !reflect.DeepEqual(opened, document) {
		t.Errorf("open sent %q with %q", opened, openQuery)
	}

	deployment, err := project.DeployProjectFile(ctx, document)
	if err != nil || deployment.Number != 3 {
		t.Fatalf("DeployProjectFile = %+v, %v", deployment, err)
	}
	if !reflect.DeepEqual(deployed, document) || deployPath != apiv0.PathPrefix+apiv0.ProjectPath(testProject.String())+"/projectfile/deploy" {
		t.Errorf("deploy sent %q to %q", deployed, deployPath)
	}
}

// TestProjectFile_RefusalCarriesTheFileIssues: a 400 of a project file names
// every problem in Problem.file_issues.
func TestProjectFile_RefusalCarriesTheFileIssues(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"type":"t","title":"Bad Request","status":400,"detail":"invalid project file: 1 problem",
			"file_issues":[{"path":"schema_version","message":"newer"}]}`))
	}))
	defer srv.Close()
	client := apiclient.New(srv.URL, srv.Client())

	_, err := client.Project(testProject).OpenProjectFile(context.Background(), 1, []byte(`{}`))
	var statusErr *apiclient.StatusError
	if !errors.As(err, &statusErr) {
		t.Fatalf("error %v, want a StatusError", err)
	}
	want := []apiv0.FileIssue{{Path: "schema_version", Message: "newer"}}
	if !reflect.DeepEqual(statusErr.Problem.FileIssues, want) {
		t.Errorf("file_issues %+v, want %+v", statusErr.Problem.FileIssues, want)
	}
}

func TestStatusError_CarriesTheProblem(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusConflict)
		// "errors" is a member this client does not know: skipped.
		w.Write([]byte(`{"type":"https://api.growscada.com/errors/conflict","title":"Conflict: Scene",
			"status":409,"detail":"Scene was changed concurrently; reload it and retry",
			"instance":"/api/v0/scenes/x","errors":[{"field":"name"}]}`))
	}))
	defer srv.Close()

	_, err := apiclient.New(srv.URL, srv.Client()).Project(testProject).UpdateScene(context.Background(), uuid.New(), apiv0.UpdateSceneRequest{Version: 1})

	var se *apiclient.StatusError
	if !errors.As(err, &se) {
		t.Fatalf("error %v is not a *StatusError", err)
	}
	want := apiv0.Problem{
		Type:     "https://api.growscada.com/errors/conflict",
		Title:    "Conflict: Scene",
		Status:   http.StatusConflict,
		Detail:   "Scene was changed concurrently; reload it and retry",
		Instance: "/api/v0/scenes/x",
	}
	if !reflect.DeepEqual(se.Problem, want) || se.Method != http.MethodPut {
		t.Errorf("got %s %+v, want PUT %+v", se.Method, se.Problem, want)
	}
	if !errors.Is(err, apiclient.ErrConflict) || errors.Is(err, apiclient.ErrNotFound) {
		t.Errorf("errors.Is: want ErrConflict only")
	}
	if !strings.HasSuffix(err.Error(), ": 409 Conflict: "+want.Detail) || !strings.HasPrefix(err.Error(), "PUT "+srv.URL) {
		t.Errorf("message %q: want the request, the status and the detail", err)
	}
}

func TestStatusError_NotProblemDetails_TitledByStatus(t *testing.T) {
	page := "<html><body><h1>502 Bad Gateway</h1>" + strings.Repeat("x", 500) + "</body></html>"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusBadGateway)
		w.Write([]byte(page))
	}))
	defer srv.Close()

	_, err := apiclient.New(srv.URL, srv.Client()).Project(testProject).ListScenes(context.Background())

	var se *apiclient.StatusError
	if !errors.As(err, &se) {
		t.Fatalf("error %v is not a *StatusError", err)
	}
	if se.Problem.Title != "Bad Gateway" || se.Problem.Status != http.StatusBadGateway || se.Method != http.MethodGet {
		t.Errorf("got %s %+v, want GET 502 Bad Gateway", se.Method, se.Problem)
	}
	if !strings.HasPrefix(se.Problem.Detail, "<html><body><h1>502 Bad Gateway</h1>") || len(se.Problem.Detail) > 210 {
		t.Errorf("detail %q: want the start of the body", se.Problem.Detail)
	}
}

func TestStatusError_JSONNotProblemDetails_KeepsTheBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		w.Write([]byte(`{"message":"rate limited"}`))
	}))
	defer srv.Close()

	_, err := apiclient.New(srv.URL, srv.Client()).Project(testProject).ListScenes(context.Background())

	var se *apiclient.StatusError
	if !errors.As(err, &se) {
		t.Fatalf("error %v is not a *StatusError", err)
	}
	if se.Problem.Title != "Too Many Requests" || se.Problem.Detail != `{"message":"rate limited"}` {
		t.Errorf("got %+v, want the body as the detail", se.Problem)
	}
}

func TestDelete_EmptyBody_Succeeds(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			return // 200 without a body, as a proxy may answer
		}
		w.WriteHeader(http.StatusOK) // a GET without a body is not a valid answer
	}))
	defer srv.Close()
	client := apiclient.New(srv.URL, srv.Client())

	if _, err := client.Project(testProject).DeleteTag(context.Background(), uuid.New(), 1); err != nil {
		t.Errorf("delete: %v", err)
	}
	if _, err := client.Project(testProject).GetTag(context.Background(), uuid.New()); err == nil {
		t.Error("get with an empty body: want an error")
	}
}

func TestDelete_BodyNotJSON_Succeeds(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("OK")) // 200 with a proxy's text
	}))
	defer srv.Close()
	client := apiclient.New(srv.URL, srv.Client())

	if _, err := client.Project(testProject).DeleteTag(context.Background(), uuid.New(), 1); err != nil {
		t.Errorf("delete: %v", err)
	}
}

func TestDelete_BodyCutShort_LeavesZero(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"scene_version": 7, "name": 5}`)) // decodes in part
	}))
	defer srv.Close()
	client := apiclient.New(srv.URL, srv.Client())

	deleted, err := client.Project(testProject).DeleteWidget(context.Background(), uuid.New(), uuid.New(), 1)
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if deleted.Version != 0 {
		t.Errorf("Version: got %d, want 0 (unknown), not a half-read value", deleted.Version)
	}
}

func TestResponses_ReuseTheConnection(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Chunked, as a streamed or large body is: its end is a chunk of its
		// own, which the decoder of one JSON value never reads.
		json.NewEncoder(w).Encode(apiv0.TagResponse{ID: uuid.New()})
		w.(http.Flusher).Flush()
	}))
	var conns atomic.Int32
	srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			conns.Add(1)
		}
	}
	srv.Start()
	defer srv.Close()
	client := apiclient.New(srv.URL, srv.Client())

	for range 3 {
		if _, err := client.Project(testProject).GetTag(context.Background(), uuid.New()); err != nil {
			t.Fatalf("get: %v", err)
		}
	}
	if got := conns.Load(); got != 1 {
		t.Errorf("connections: got %d, want 1 reused by every request", got)
	}
}

func TestRequest_CannotBeBuilt_IsNoNetworkError(t *testing.T) {
	client := apiclient.New("http://bad host:port", http.DefaultClient)

	_, err := client.Project(testProject).ListTags(context.Background())

	var ue *url.Error
	if err == nil || errors.As(err, &ue) {
		t.Errorf("got %v, want an error that is not a *url.Error: nothing was sent", err)
	}
}

func TestOnServerVersion_SeveralAreAllCalled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(contract.SchemaVersionHeader, "0.7")
		w.Write([]byte(`{"tags":[]}`))
	}))
	defer srv.Close()
	var calls []string
	client := apiclient.New(srv.URL, srv.Client(),
		apiclient.OnServerVersion(func(contract.SchemaVersion) { calls = append(calls, "first") }),
		apiclient.OnServerVersion(func(contract.SchemaVersion) { calls = append(calls, "second") }))

	client.Project(testProject).ListTags(context.Background())

	if want := []string{"first", "second"}; !slices.Equal(calls, want) {
		t.Errorf("got %v, want %v", calls, want)
	}
}

func TestOnServerVersion(t *testing.T) {
	for name, tc := range map[string]struct {
		header string
		status int
		want   []contract.SchemaVersion
	}{
		"stated":                {"0.7", http.StatusOK, []contract.SchemaVersion{{Major: 0, Minor: 7}}},
		"stated on an error":    {"0.7", http.StatusNotFound, []contract.SchemaVersion{{Major: 0, Minor: 7}}},
		"missing":               {"", http.StatusOK, nil},
		"does not parse":        {"zero.seven", http.StatusOK, nil},
		"MAJOR without a MINOR": {"1", http.StatusOK, nil},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.header != "" {
					w.Header().Set(contract.SchemaVersionHeader, tc.header)
				}
				w.WriteHeader(tc.status)
				w.Write([]byte(`{"tags":[]}`))
			}))
			defer srv.Close()
			var got []contract.SchemaVersion
			client := apiclient.New(srv.URL, srv.Client(),
				apiclient.OnServerVersion(func(v contract.SchemaVersion) { got = append(got, v) }))

			client.Project(testProject).ListTags(context.Background())

			if !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestResponse_UnknownFields_AreSkipped(t *testing.T) {
	// A newer server (higher MINOR) may add fields; this client must keep working.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"tags":[{"id":"00000000-0000-0000-0000-000000000001","name":"t","type":"integer",
			"value":"1","quality":"good","version":3,"unit":"rpm"}],"next_page":"x"}`))
	}))
	defer srv.Close()

	tags, err := apiclient.New(srv.URL, srv.Client()).Project(testProject).ListTags(context.Background())
	if err != nil || len(tags) != 1 || tags[0].Version != 3 {
		t.Fatalf("got %+v, %v", tags, err)
	}
}

// TestDraftChanges_RoundTrip: the state, undo and redo of a Project's and a
// Library's Draft are under the scope's path, the commands carrying the
// Version the client states (ADR 0017).
func TestDraftChanges_RoundTrip(t *testing.T) {
	type request struct {
		method string
		path   string
		body   string
	}
	var seen []request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := ""
		if r.Body != nil {
			data, _ := io.ReadAll(r.Body)
			body = string(data)
		}
		seen = append(seen, request{method: r.Method, path: r.URL.Path, body: body})
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"version":42,"can_undo":true,"can_redo":true,"undo_description":"Create tag pressure","redo_description":"Delete tag pressure"}`))
	}))
	defer srv.Close()
	client := apiclient.New(srv.URL, srv.Client())
	ctx := context.Background()
	libraryID := uuid.MustParse("d0000000-0000-4000-8000-000000000001")

	project := client.Project(testProject)
	state, err := project.DraftChanges(ctx)
	if err != nil || state.Version != 42 || !state.CanUndo || state.UndoDescription != "Create tag pressure" {
		t.Fatalf("DraftChanges: %+v, %v", state, err)
	}
	if _, err := project.UndoDraftChange(ctx, 41); err != nil {
		t.Fatalf("UndoDraftChange: %v", err)
	}
	if _, err := project.RedoDraftChange(ctx, 43); err != nil {
		t.Fatalf("RedoDraftChange: %v", err)
	}
	library := client.Library(libraryID)
	if _, err := library.DraftChanges(ctx); err != nil {
		t.Fatalf("library DraftChanges: %v", err)
	}
	if _, err := library.UndoDraftChange(ctx, 3); err != nil {
		t.Fatalf("library UndoDraftChange: %v", err)
	}
	if _, err := library.RedoDraftChange(ctx, 4); err != nil {
		t.Fatalf("library RedoDraftChange: %v", err)
	}

	projectBase := "/api/v0/projects/" + testProject.String() + apiv0.DraftChangesPath
	libraryBase := apiv0.PathPrefix + apiv0.LibraryPath(libraryID.String()) + apiv0.DraftChangesPath
	want := []request{
		{http.MethodGet, projectBase, ""},
		{http.MethodPost, projectBase + "/undo", `{"version":41}`},
		{http.MethodPost, projectBase + "/redo", `{"version":43}`},
		{http.MethodGet, libraryBase, ""},
		{http.MethodPost, libraryBase + "/undo", `{"version":3}`},
		{http.MethodPost, libraryBase + "/redo", `{"version":4}`},
	}
	if !reflect.DeepEqual(seen, want) {
		t.Errorf("the client sent %+v, want %+v", seen, want)
	}
}

// TestWidgetTypeOrder_RoundTrip: the order of one library's WidgetTypes is
// read and written under the path that names the library, and an empty order
// is sent as [] rather than null, which the schema forbids (task 99).
func TestWidgetTypeOrder_RoundTrip(t *testing.T) {
	library := uuid.MustParse("d0000000-0000-4000-8000-000000000001")
	typeID := uuid.MustParse("a1b2c3d4-0001-4000-8000-000000000001")
	path := "/api/v0/settings/libraries/" + library.String() + "/widget-type-order"

	type request struct {
		method string
		path   string
		body   string
	}
	var seen []request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read the body: %v", err)
		}
		seen = append(seen, request{r.Method, r.URL.Path, string(raw)})
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			w.Write([]byte(`{"version":0,"widget_type_ids":[]}`))
			return
		}
		w.Write([]byte(`{"version":1,"widget_type_ids":["` + typeID.String() + `"]}`))
	}))
	defer srv.Close()
	client := apiclient.New(srv.URL, srv.Client())
	ctx := context.Background()

	found, err := client.WidgetTypeOrder(ctx, library)
	if err != nil {
		t.Fatalf("WidgetTypeOrder: %v", err)
	}
	if found.Version != 0 || found.WidgetTypeIDs == nil || len(found.WidgetTypeIDs) != 0 {
		t.Errorf("the order read: version %d, ids %v; want 0 and []", found.Version, found.WidgetTypeIDs)
	}

	saved, err := client.SetWidgetTypeOrder(ctx, library, 0, nil)
	if err != nil {
		t.Fatalf("SetWidgetTypeOrder: %v", err)
	}
	if saved.Version != 1 || len(saved.WidgetTypeIDs) != 1 || saved.WidgetTypeIDs[0] != typeID {
		t.Errorf("the order stored: version %d, ids %v", saved.Version, saved.WidgetTypeIDs)
	}

	want := []request{
		{http.MethodGet, path, ""},
		{http.MethodPut, path, `{"version":0,"widget_type_ids":[]}`},
	}
	if !reflect.DeepEqual(seen, want) {
		t.Errorf("the client sent %+v, want %+v", seen, want)
	}
}

// recordedRequest is one request the fake server saw: the method, the URI
// with its query and the body.
type recordedRequest struct {
	method string
	uri    string
	body   string
}

// recordServer answers every request with answer and remembers what it was
// asked.
func recordServer(t *testing.T, seen *[]recordedRequest, answer func(w http.ResponseWriter, r *http.Request)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read the body: %v", err)
		}
		*seen = append(*seen, recordedRequest{r.Method, r.URL.RequestURI(), string(raw)})
		w.Header().Set("Content-Type", "application/json")
		answer(w, r)
	}))
}

// TestDevices_RoundTrip: the Devices of a project are read and written under
// /devices, every write of the Draft stating its Version (task 66_1).
func TestDevices_RoundTrip(t *testing.T) {
	deviceID := uuid.MustParse("e0000000-0000-4000-8000-000000000001")
	deviceJSON := `{"id":"` + deviceID.String() + `","name":"sim","comment":"bench","protocol":"simulation","config":{"interval":"500ms"},"version":3}`
	var seen []recordedRequest
	srv := recordServer(t, &seen, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if strings.HasSuffix(r.URL.Path, "/devices") {
				w.Write([]byte(`{"devices":[` + deviceJSON + `]}`))
				return
			}
			w.Write([]byte(deviceJSON))
		case http.MethodPost:
			w.WriteHeader(http.StatusCreated)
			w.Write([]byte(`{"id":"` + deviceID.String() + `","version":1}`))
		case http.MethodPut:
			w.Write([]byte(`{"version":2}`))
		default: // DELETE
			w.Write([]byte(deviceJSON))
		}
	})
	defer srv.Close()
	client := apiclient.New(srv.URL, srv.Client())
	ctx := context.Background()
	project := client.Project(testProject)

	devices, err := project.ListDevices(ctx)
	if err != nil || len(devices) != 1 || devices[0].ID != deviceID || devices[0].Protocol != "simulation" {
		t.Fatalf("ListDevices: %+v, %v", devices, err)
	}
	if _, err := project.GetDevice(ctx, deviceID); err != nil {
		t.Fatalf("GetDevice: %v", err)
	}
	created, err := project.CreateDevice(ctx, apiv0.CreateDeviceRequest{
		Name: "sim", Comment: "bench", Protocol: "simulation",
		Config: apiv0.JSONObject(`{"interval":"500ms"}`), Version: 5,
	})
	if err != nil || created.ID != deviceID || created.Version != 1 {
		t.Fatalf("CreateDevice: %+v, %v", created, err)
	}
	if _, err := project.UpdateDevice(ctx, deviceID, apiv0.UpdateDeviceRequest{
		Name: "sim", Comment: "bench", Protocol: "simulation", Version: 6,
	}); err != nil {
		t.Fatalf("UpdateDevice: %v", err)
	}
	if _, err := project.DeleteDevice(ctx, deviceID, 7); err != nil {
		t.Fatalf("DeleteDevice: %v", err)
	}

	base := "/api/v0/projects/" + testProject.String() + "/devices"
	want := []recordedRequest{
		{http.MethodGet, base, ""},
		{http.MethodGet, base + "/" + deviceID.String(), ""},
		{http.MethodPost, base, `{"name":"sim","comment":"bench","protocol":"simulation","config":{"interval":"500ms"},"version":5}`},
		{http.MethodPut, base + "/" + deviceID.String(), `{"name":"sim","comment":"bench","protocol":"simulation","config":{},"version":6}`},
		{http.MethodDelete, base + "/" + deviceID.String() + "?version=7", ""},
	}
	if !reflect.DeepEqual(seen, want) {
		t.Errorf("the client sent %+v, want %+v", seen, want)
	}
}

// TestEnvironments_RoundTrip: the Environments of a project and their pairs
// (Environment, Device) under /environments; the pair's PUT answers 201 when
// it adds the pair and 200 when it changes it, and the client takes both
// (task 66_1).
func TestEnvironments_RoundTrip(t *testing.T) {
	environmentID := uuid.MustParse("e1000000-0000-4000-8000-000000000001")
	deviceID := uuid.MustParse("e0000000-0000-4000-8000-000000000001")
	environmentJSON := `{"id":"` + environmentID.String() + `","name":"bench","comment":"c","version":3}`
	pairJSON := `{"environment_id":"` + environmentID.String() + `","device_id":"` + deviceID.String() + `","params":{"address":"127.0.0.1:1502"},"version":4}`
	var seen []recordedRequest
	pairPuts := 0
	srv := recordServer(t, &seen, func(w http.ResponseWriter, r *http.Request) {
		isPair := strings.Contains(r.URL.Path, "/devices")
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/environments"):
			w.Write([]byte(`{"environments":[` + environmentJSON + `]}`))
		case r.Method == http.MethodGet && isPair:
			w.Write([]byte(`{"devices":[` + pairJSON + `]}`))
		case r.Method == http.MethodGet:
			w.Write([]byte(environmentJSON))
		case r.Method == http.MethodPost:
			w.WriteHeader(http.StatusCreated)
			w.Write([]byte(`{"id":"` + environmentID.String() + `","version":1}`))
		case r.Method == http.MethodPut && isPair:
			pairPuts++
			if pairPuts == 1 {
				w.WriteHeader(http.StatusCreated)
			}
			w.Write([]byte(pairJSON))
		case r.Method == http.MethodPut:
			w.Write([]byte(`{"version":2}`))
		case r.Method == http.MethodDelete && isPair:
			w.Write([]byte(pairJSON))
		default: // DELETE of the Environment
			w.Write([]byte(environmentJSON))
		}
	})
	defer srv.Close()
	client := apiclient.New(srv.URL, srv.Client())
	ctx := context.Background()
	project := client.Project(testProject)

	environments, err := project.ListEnvironments(ctx)
	if err != nil || len(environments) != 1 || environments[0].ID != environmentID {
		t.Fatalf("ListEnvironments: %+v, %v", environments, err)
	}
	if _, err := project.GetEnvironment(ctx, environmentID); err != nil {
		t.Fatalf("GetEnvironment: %v", err)
	}
	created, err := project.CreateEnvironment(ctx, apiv0.CreateEnvironmentRequest{Name: "bench", Comment: "c", Version: 5})
	if err != nil || created.ID != environmentID || created.Version != 1 {
		t.Fatalf("CreateEnvironment: %+v, %v", created, err)
	}
	if _, err := project.UpdateEnvironment(ctx, environmentID, apiv0.UpdateEnvironmentRequest{Name: "bench", Comment: "c", Version: 6}); err != nil {
		t.Fatalf("UpdateEnvironment: %v", err)
	}
	if _, err := project.DeleteEnvironment(ctx, environmentID, 7); err != nil {
		t.Fatalf("DeleteEnvironment: %v", err)
	}

	pairs, err := project.ListEnvironmentDevices(ctx, environmentID)
	if err != nil || len(pairs) != 1 || pairs[0].DeviceID != deviceID {
		t.Fatalf("ListEnvironmentDevices: %+v, %v", pairs, err)
	}
	added, err := project.PutEnvironmentDevice(ctx, environmentID, deviceID, apiv0.UpdateEnvironmentDeviceRequest{
		Params: apiv0.JSONObject(`{"address":"127.0.0.1:1502"}`), Version: 8,
	})
	if err != nil || added.DeviceID != deviceID {
		t.Fatalf("PutEnvironmentDevice (201): %+v, %v", added, err)
	}
	if _, err := project.PutEnvironmentDevice(ctx, environmentID, deviceID, apiv0.UpdateEnvironmentDeviceRequest{
		Params: apiv0.JSONObject(`{"address":"127.0.0.1:1502"}`), Version: 9,
	}); err != nil {
		t.Fatalf("PutEnvironmentDevice (200): %v", err)
	}
	if _, err := project.DeleteEnvironmentDevice(ctx, environmentID, deviceID, 10); err != nil {
		t.Fatalf("DeleteEnvironmentDevice: %v", err)
	}

	base := "/api/v0/projects/" + testProject.String() + "/environments"
	pairPath := base + "/" + environmentID.String() + "/devices/" + deviceID.String()
	want := []recordedRequest{
		{http.MethodGet, base, ""},
		{http.MethodGet, base + "/" + environmentID.String(), ""},
		{http.MethodPost, base, `{"name":"bench","comment":"c","version":5}`},
		{http.MethodPut, base + "/" + environmentID.String(), `{"name":"bench","comment":"c","version":6}`},
		{http.MethodDelete, base + "/" + environmentID.String() + "?version=7", ""},
		{http.MethodGet, base + "/" + environmentID.String() + "/devices", ""},
		{http.MethodPut, pairPath, `{"params":{"address":"127.0.0.1:1502"},"version":8}`},
		{http.MethodPut, pairPath, `{"params":{"address":"127.0.0.1:1502"},"version":9}`},
		{http.MethodDelete, pairPath + "?version=10", ""},
	}
	if !reflect.DeepEqual(seen, want) {
		t.Errorf("the client sent %+v, want %+v", seen, want)
	}
}

// TestPutEnvironmentDeviceParams_SendsTheTextVerbatim: the parameters of a
// pair go to the server exactly as they were typed, an invalid JSON text
// included — the server is the only validator and answers its 400 — rather
// than failing in this client's encoder (task 66_3).
func TestPutEnvironmentDeviceParams_SendsTheTextVerbatim(t *testing.T) {
	environmentID := uuid.MustParse("e1000000-0000-4000-8000-000000000001")
	deviceID := uuid.MustParse("e0000000-0000-4000-8000-000000000001")
	pairJSON := `{"environment_id":"` + environmentID.String() + `","device_id":"` + deviceID.String() + `","params":{"address":"127.0.0.1:1502"},"version":4}`
	var seen []recordedRequest
	srv := recordServer(t, &seen, func(w http.ResponseWriter, r *http.Request) {
		if last := seen[len(seen)-1]; !json.Valid([]byte(last.body)) {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"title":"Bad Request","status":400,"detail":"unexpected end of JSON input"}`))
			return
		}
		w.Write([]byte(pairJSON))
	})
	defer srv.Close()
	client := apiclient.New(srv.URL, srv.Client())
	ctx := context.Background()
	project := client.Project(testProject)

	if _, err := project.PutEnvironmentDeviceParams(ctx, environmentID, deviceID,
		[]byte(`{"address":"10.0.0.1:1502"}`), 11); err != nil {
		t.Fatalf("PutEnvironmentDeviceParams: %v", err)
	}
	if _, err := project.PutEnvironmentDeviceParams(ctx, environmentID, deviceID,
		[]byte(`{"address":`), 12); !strings.Contains(err.Error(), "unexpected end of JSON input") {
		t.Fatalf("an invalid text: %v, want the server's 400", err)
	}

	pairPath := "/api/v0/projects/" + testProject.String() + "/environments/" +
		environmentID.String() + "/devices/" + deviceID.String()
	want := []recordedRequest{
		{http.MethodPut, pairPath, `{"params":{"address":"10.0.0.1:1502"},"version":11}`},
		{http.MethodPut, pairPath, `{"params":{"address":,"version":12}`},
	}
	if !reflect.DeepEqual(seen, want) {
		t.Errorf("the client sent %+v, want %+v", seen, want)
	}
}

// TestDeviceTokens_RoundTrip: the tokens of a project and of its Devices —
// reads of the metadata and the three token commands, none of them stating a
// Version: a token is not content (task 66_1, ADR 0004).
func TestDeviceTokens_RoundTrip(t *testing.T) {
	deviceID := uuid.MustParse("e0000000-0000-4000-8000-000000000001")
	metadataJSON := `{"device_id":"` + deviceID.String() + `","fingerprint":"a1b2c3d4e5f6","issued_at":"2026-12-01T10:00:00Z"}`
	var seen []recordedRequest
	srv := recordServer(t, &seen, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			if strings.HasSuffix(r.URL.Path, "/device-tokens") {
				w.Write([]byte(`{"tokens":[` + metadataJSON + `]}`))
				return
			}
			w.Write([]byte(metadataJSON))
		case http.MethodPost:
			w.WriteHeader(http.StatusCreated)
			if strings.HasSuffix(r.URL.Path, "/rotate") {
				w.Write([]byte(`{"token":"gsc_dev_rotated"}`))
				return
			}
			w.Write([]byte(`{"token":"gsc_dev_issued"}`))
		default: // DELETE
			w.Write([]byte(metadataJSON))
		}
	})
	defer srv.Close()
	client := apiclient.New(srv.URL, srv.Client())
	ctx := context.Background()
	project := client.Project(testProject)

	tokens, err := project.ListDeviceTokens(ctx)
	if err != nil || len(tokens) != 1 || tokens[0].DeviceID != deviceID || tokens[0].Fingerprint != "a1b2c3d4e5f6" {
		t.Fatalf("ListDeviceTokens: %+v, %v", tokens, err)
	}
	if tokens[0].IssuedAt.UTC().Format("2006-01-02T15:04:05Z") != "2026-12-01T10:00:00Z" {
		t.Errorf("IssuedAt: got %v", tokens[0].IssuedAt)
	}
	if _, err := project.GetDeviceToken(ctx, deviceID); err != nil {
		t.Fatalf("GetDeviceToken: %v", err)
	}
	issued, err := project.IssueDeviceToken(ctx, deviceID)
	if err != nil || issued.Token != "gsc_dev_issued" {
		t.Fatalf("IssueDeviceToken: %+v, %v", issued, err)
	}
	rotated, err := project.RotateDeviceToken(ctx, deviceID)
	if err != nil || rotated.Token != "gsc_dev_rotated" {
		t.Fatalf("RotateDeviceToken: %+v, %v", rotated, err)
	}
	if _, err := project.RevokeDeviceToken(ctx, deviceID); err != nil {
		t.Fatalf("RevokeDeviceToken: %v", err)
	}

	base := "/api/v0/projects/" + testProject.String()
	tokenPath := base + "/devices/" + deviceID.String() + "/token"
	want := []recordedRequest{
		{http.MethodGet, base + "/device-tokens", ""},
		{http.MethodGet, tokenPath, ""},
		{http.MethodPost, tokenPath, ""},
		{http.MethodPost, tokenPath + "/rotate", ""},
		{http.MethodDelete, tokenPath, ""},
	}
	if !reflect.DeepEqual(seen, want) {
		t.Errorf("the client sent %+v, want %+v", seen, want)
	}
}
