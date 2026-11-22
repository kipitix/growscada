package project

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/maxence-charriere/go-app/v11/pkg/app"

	projectv0 "github.com/kipitix/growscada/contract/project/v0"
)

// documentOfFile encodes a ProjectFile as the picked bytes.
func documentOfFile(t *testing.T, file projectv0.ProjectFile) []byte {
	t.Helper()
	data, err := json.Marshal(file)
	if err != nil {
		t.Fatalf("encode the document: %v", err)
	}
	return data
}

// TestSavedStatesPage_CarriesTheProjectFile: a project file is a Draft or a
// saved state as one document, so the saved states page downloads both and
// offers the file to upload — an icon, not a word (task 104, task 105; ADR
// 0018).
func TestSavedStatesPage_CarriesTheProjectFile(t *testing.T) {
	f := startProject(t)
	f.run()
	f.p.saveAuthor = "Ada"
	f.p.saveSavedState(f.p.compoCtx, "First save")
	f.run()
	f.e.TakeToasts() // the Save's own confirmation

	f.p.openHistory(f.p.compoCtx)
	f.run()
	html := app.HTMLString(f.p.Render())
	for _, want := range []string{
		`data-projectfile-input="open"`, `data-icon="upload"`,
		`data-download-draft`,
		`data-saved-state-download="1"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the saved states page lacks %q: %s", want, html)
		}
	}
	// The old page is gone: no row and no bar action of it is left.
	if strings.Contains(html, "Project file") || strings.Contains(html, "Deploy a file") {
		t.Errorf("the removed Project file page is still on screen: %s", html)
	}
}

// TestSavedStatesPage_OpenShowsTheConfirmation: a picked file is shown with its
// schema, project and counts before anything is applied, and its way out drops
// it (ADR 0018).
func TestSavedStatesPage_OpenShowsTheConfirmation(t *testing.T) {
	f := startProject(t)
	f.p.openHistory(f.p.compoCtx)
	file, err := f.api.DraftProjectFile(context.Background())
	if err != nil {
		t.Fatalf("download the draft: %v", err)
	}
	f.p.pickProjectFile(f.p.compoCtx, "draft.json", file.Data)
	html := app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-projectfile-confirmation="open"`) {
		t.Fatalf("the picked file has no confirmation: %s", html)
	}
	for _, want := range []string{"draft.json", "Schema " + projectv0.SchemaVersion().String(),
		"tags", "library imports", "replaces the whole Draft", "undo restores", ">Open<"} {
		if !strings.Contains(html, want) {
			t.Errorf("the confirmation does not show %q: %s", want, html)
		}
	}

	f.p.clearPickedProjectFile()
	f.run()
	if html := app.HTMLString(f.p.Render()); strings.Contains(html, `data-projectfile-confirmation`) {
		t.Errorf("the dropped file is still confirmed: %s", html)
	}
}

// TestSavedStatesPage_DownloadAsksTheServer: the page's download reads the file
// from the server; the browser's Blob is a no-op in the test engine, so the
// check is that the call completes without a refusal and the page stays.
func TestSavedStatesPage_DownloadAsksTheServer(t *testing.T) {
	f := startProject(t)
	f.p.openHistory(f.p.compoCtx)
	f.p.downloadDraftProjectFile(f.p.compoCtx)
	f.run()
	f.noToasts()

	if f.p.projectFileBusy {
		t.Error("the download is still in flight")
	}
	if f.p.screen != screenSavedStates {
		t.Error("the page closed on a download")
	}
}

// TestSavedStatesPage_OpenRestoresTheDraft: opening a downloaded file restores
// what was deleted, reloads the content and the stack, and stays on the page
// the file was picked on.
func TestSavedStatesPage_OpenRestoresTheDraft(t *testing.T) {
	f := startProject(t)
	created := createTag(t, f.api, "speed", "integer")
	f.p.loadDraftState(f.p.compoCtx)
	f.run()
	file, err := f.api.DraftProjectFile(context.Background())
	if err != nil {
		t.Fatalf("download the draft: %v", err)
	}
	if _, err := f.api.DeleteTag(context.Background(), created, f.p.draftVersion()); err != nil {
		t.Fatalf("delete the tag: %v", err)
	}
	f.p.loadDraftState(f.p.compoCtx)
	f.run()

	f.p.openHistory(f.p.compoCtx)
	f.p.pickProjectFile(f.p.compoCtx, "draft.json", file.Data)
	f.p.openPendingProjectFile(f.p.compoCtx)
	f.run()
	f.noToasts()

	if f.p.screen != screenSavedStates || f.p.pendingProjectFile != nil {
		t.Errorf("the page did not keep the picked file in its place: screen %q, pending %+v",
			f.p.screen, f.p.pendingProjectFile)
	}
	if _, ok := f.p.findTag(created); !ok {
		t.Errorf("the opened file did not restore the tag: %+v", f.p.tags)
	}
	if !f.p.changesLoaded {
		t.Error("the DraftChange stack was not reread after the open")
	}
}

// TestSavedStatesPage_FileIssuesAreAList: the server's file_issues are shown as
// a list of paths and messages, and the page stays open.
func TestSavedStatesPage_FileIssuesAreAList(t *testing.T) {
	f := startProject(t)
	f.p.openHistory(f.p.compoCtx)
	f.p.pickProjectFile(f.p.compoCtx, "empty.json", []byte(`{}`))
	f.p.openPendingProjectFile(f.p.compoCtx)
	f.run()

	if f.p.screen != screenSavedStates {
		t.Error("the page closed on a refused file")
	}
	html := app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-projectfile-issues`) {
		t.Fatalf("the problems are not listed: %s", html)
	}
	if !strings.Contains(html, "project_id:") {
		t.Errorf("the list does not name the path: %s", html)
	}
	if toasts := f.e.TakeToasts(); len(toasts) != 0 {
		t.Errorf("a refused file is a toast instead of a list: %+v", toasts)
	}
}

// TestDeploymentsPage_MarksAFileDeploymentAndOffersDownloads: a Deployment made
// of a file (by the API, since the UI no longer offers one) is shown as a Deploy
// of a file, and each row offers its own download (task 104).
func TestDeploymentsPage_MarksAFileDeploymentAndOffersDownloads(t *testing.T) {
	url, api := newServer(t)
	file := projectv0.ProjectFile{Header: projectv0.Header{
		SchemaVersion: projectv0.SchemaVersion(), ProjectID: api.ID(),
	}}
	if _, err := api.DeployProjectFile(context.Background(), documentOfFile(t, file)); err != nil {
		t.Fatalf("deploy a file: %v", err)
	}
	f := mount(t, url, api)
	f.p.openDeploymentsDialog(f.p.compoCtx)
	f.run()
	f.noToasts()

	html := app.HTMLString(f.p.Render())
	if !strings.Contains(html, "Deployed from file") {
		t.Errorf("the list does not say the Deployment came from a file: %s", html)
	}
	if !strings.Contains(html, `data-deployment-download="1"`) {
		t.Errorf("the row offers no download: %s", html)
	}
}
