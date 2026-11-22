package project

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	projectv0 "github.com/kipitix/growscada/contract/project/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// The project file of a Project (task 39, ADR 0018; task 104): the saved states
// page carries it, since a project file is a Draft or a saved state as one
// document. There the Draft and any saved state are downloaded, and a picked
// file is opened as the whole Draft — a file is read once, confirmed with its
// counts, and does not survive a reload or another screen. Deploying a file is
// no longer offered: a Deployment is made of a saved state on the Deployments
// page, while the API keeps the route for the tools that use it.

// pendingProjectFile is a picked file waiting for confirmation.
type pendingProjectFile struct {
	name string
	data []byte
	file projectv0.ProjectFile
}

// downloadDraftProjectFile saves the Draft as a ProjectFile. A Draft the
// builder refuses is the toast, as any other server error.
func (p *Project) downloadDraftProjectFile(ctx app.Context) {
	if p.content == nil || p.projectFileBusy {
		return
	}
	p.projectFileBusy = true
	callContent(p, func(c context.Context, pc *apiclient.ProjectClient) (apiclient.ProjectFileDownload, error) {
		return pc.DraftProjectFile(c)
	}, func(ctx app.Context, download apiclient.ProjectFileDownload) {
		p.projectFileBusy = false
		saveProjectFile(download.Filename, download.Data)
		ctx.Update()
	}, func(ctx app.Context, err error) {
		p.projectFileBusy = false
		uiutil.ShowError(ctx, err)
		ctx.Update()
	})
}

// downloadSavedStateProjectFile saves the ProjectFile a saved state fixed.
func (p *Project) downloadSavedStateProjectFile(ctx app.Context, number int) {
	if p.content == nil {
		return
	}
	callContent(p, func(c context.Context, pc *apiclient.ProjectClient) (apiclient.ProjectFileDownload, error) {
		return pc.SavedStateProjectFile(c, number)
	}, func(ctx app.Context, download apiclient.ProjectFileDownload) {
		saveProjectFile(download.Filename, download.Data)
		ctx.Update()
	}, nil)
}

// downloadDeploymentProjectFile saves the document of a Deployment.
func (p *Project) downloadDeploymentProjectFile(ctx app.Context, number int) {
	if p.content == nil {
		return
	}
	callContent(p, func(c context.Context, pc *apiclient.ProjectClient) (apiclient.ProjectFileDownload, error) {
		return pc.DeploymentProjectFile(c, number)
	}, func(ctx app.Context, download apiclient.ProjectFileDownload) {
		saveProjectFile(download.Filename, download.Data)
		ctx.Update()
	}, nil)
}

// pickProjectFile shows the confirmation of a picked file: its name, schema
// version, project and counts. A document that is not JSON is a problem of the
// file, listed in the page instead of a toast.
func (p *Project) pickProjectFile(ctx app.Context, name string, data []byte) {
	var file projectv0.ProjectFile
	if err := json.Unmarshal(data, &file); err != nil {
		p.pendingProjectFile = nil
		p.projectFileIssues = []apiv0.FileIssue{{Path: "", Message: err.Error()}}
		p.projectFileDetail = "the file is not a project file"
		ctx.Update()
		return
	}
	p.pendingProjectFile = &pendingProjectFile{name: name, data: data, file: file}
	p.projectFileIssues = nil
	p.projectFileDetail = ""
	ctx.Update()
}

// openPendingProjectFile opens the confirmed file as the Draft.
func (p *Project) openPendingProjectFile(ctx app.Context) {
	pending := p.pendingProjectFile
	if pending == nil || p.projectFileBusy {
		return
	}
	p.doOpenProjectFile(ctx, pending)
}

// doOpenProjectFile opens the file as the whole Draft: one DraftChange, and
// the content and the stack are reread afterwards. The page stays: the opened
// file is the Draft the page's rows belong to.
func (p *Project) doOpenProjectFile(ctx app.Context, pending *pendingProjectFile) {
	if p.waitMoves(ctx, func(ctx app.Context) { p.doOpenProjectFile(ctx, pending) }) {
		return
	}
	p.projectFileBusy = true
	mark := p.markDraft()
	callContent(p, func(c context.Context, pc *apiclient.ProjectClient) (apiv0.DraftStateResponse, error) {
		return pc.OpenProjectFile(c, p.draftVersion(), pending.data)
	}, func(ctx app.Context, opened apiv0.DraftStateResponse) {
		p.projectFileBusy = false
		p.observeDraftVersion(mark, opened.Version)
		p.clearPickedProjectFile()
		// The whole Draft was replaced: the Scene list is the truth whatever
		// Version it states, and it rereads the Widgets of the selected Scene
		// (setScenes, task 72_6).
		p.contentReplacements++
		p.loadScenes(ctx)
		p.loadTags(ctx)
		p.loadWidgetTypes(ctx)
		p.loadImports(ctx)
		p.loadDeploy(ctx)
		p.loadDraftState(ctx)
		p.loadDraftChanges(ctx)
		p.loadSavedStates(ctx)
		ctx.Update()
	}, func(ctx app.Context, err error) {
		p.projectFileBusy = false
		p.showProjectFileError(ctx, err)
	})
}

// clearPickedProjectFile forgets a picked file: it is a one-off, so leaving
// the saved states page drops it.
func (p *Project) clearPickedProjectFile() {
	p.pendingProjectFile = nil
	p.projectFileIssues = nil
	p.projectFileDetail = ""
}

// showProjectFileError lists every problem the server found in the file; any
// other failure is a toast.
func (p *Project) showProjectFileError(ctx app.Context, err error) {
	var statusErr *apiclient.StatusError
	if errors.As(err, &statusErr) && len(statusErr.Problem.FileIssues) > 0 {
		p.projectFileIssues = statusErr.Problem.FileIssues
		p.projectFileDetail = statusErr.Problem.Detail
		ctx.Update()
		return
	}
	uiutil.ShowError(ctx, err)
	ctx.Update()
}

// renderProjectFileOpenButton is the saved states page's upload: a labelled
// file input behind an icon button, so a click and the file's choice are one
// control (task 104, task 105).
func (p *Project) renderProjectFileOpenButton() app.UI {
	const label = "Open a project file"
	title := "Open a project file: replace the whole Draft with it; it can be undone"
	if p.projectFileBusy {
		return uiutil.IconButton(uiutil.IconUpload(), "", false, "Wait for the Draft to be read",
			uiutil.ButtonBar, func(app.Context, app.Event) {}, app.EventScope("projectfile", "open")).
			Attr("data-projectfile-open", "true")
	}
	input := app.Input().
		Type("file").
		Accept(".json,application/json").
		ID("projectfile-open").
		Name("projectfile-open").
		Attr("data-projectfile-input", "open").
		Attr("aria-label", label).
		Title(title).
		Style("position", "absolute").
		Style("inline-size", "1px").
		Style("block-size", "1px").
		Style("opacity", "0").
		Style("overflow", "hidden")
	// A file picker must be a label wrapping the input: a button cannot open
	// the browser's picker, so this one carries the metric of the panel's icon
	// buttons itself rather than going through uiutil.Button.
	return app.Label().
		Attr("data-projectfile-open", "true").
		Title(title).
		Style("position", "relative").
		Style("display", "inline-flex").
		Style("align-items", "center").
		Style("justify-content", "center").
		Style("box-sizing", "border-box").
		Style("padding", "6px").
		Style("cursor", "pointer").
		Style("border", "1px solid var(--border-input)").
		Style("border-radius", "4px").
		Style("background", "var(--bg-hover)").
		Style("color", "var(--text)").
		Body(
			uiutil.IconUpload(),
			input.OnChange(func(ctx app.Context, e app.Event) {
				files := e.Get("target").Get("files")
				if files.Length() == 0 {
					return
				}
				readProjectFile(files.Index(0), func(name string, data []byte, err error) {
					p.compoCtx.Dispatch(func(ctx app.Context) {
						if err != nil {
							p.pendingProjectFile = nil
							p.projectFileIssues = []apiv0.FileIssue{{Path: "", Message: err.Error()}}
							p.projectFileDetail = "the file cannot be read"
							ctx.Update()
							return
						}
						p.pickProjectFile(ctx, name, data)
					})
				})
			}),
		)
}

// renderProjectFileNotice is what the picked file has to say above the list of
// the saved states: its confirmation, or the problems the server found in it.
// Nothing is shown while no file is picked.
func (p *Project) renderProjectFileNotice() app.UI {
	body := []app.UI{}
	if p.pendingProjectFile != nil {
		body = append(body, p.renderProjectFileConfirmation(p.pendingProjectFile))
	}
	if len(p.projectFileIssues) > 0 {
		body = append(body, p.renderProjectFileIssues())
	}
	if len(body) == 0 {
		return nil
	}
	return app.Div().
		Attr("data-projectfile-notice", "true").
		Style("padding", "8px 10px").
		Style("border-bottom", "1px solid var(--border)").
		Body(body...)
}

// renderProjectFileConfirmation is the picked file as it would apply: what it
// is, what it would do, and a warning when it configures another project.
func (p *Project) renderProjectFileConfirmation(pending *pendingProjectFile) app.UI {
	file := pending.file
	widgets := 0
	for _, scene := range file.Scenes {
		widgets += len(scene.Widgets)
	}
	lines := []app.UI{
		app.P().
			Style("margin", "0 0 4px").
			Style("font-weight", "600").
			Text(pending.name),
		app.P().
			Style("margin", "0 0 4px").
			Style("color", "var(--text-2)").
			Text(fmt.Sprintf("Schema %s · project %s", file.SchemaVersion, file.ProjectID)),
		app.P().
			Style("margin", "0 0 4px").
			Style("color", "var(--text-2)").
			Text(fmt.Sprintf("%d tags, %d scenes, %d widgets, %d devices, %d environments, %d library imports",
				len(file.Tags), len(file.Scenes), widgets, len(file.Devices), len(file.Environments), len(file.LibraryImports))),
		app.P().
			Style("margin", "0 0 4px").
			Text("Open it as the Draft: it replaces the whole Draft, and undo restores the previous one."),
	}
	mismatch := file.ProjectID != p.projectID
	if mismatch {
		lines = append(lines, app.P().
			Style("margin", "0 0 4px").
			Style("color", "var(--toast-warn-title)").
			Text("The file configures another project and is refused."))
	}
	confirm := app.Button().
		Attr("data-projectfile-confirm", "true").
		Disabled(p.projectFileBusy || mismatch).
		Style("padding", "4px 12px").
		Style("font-size", "13px").
		Style("cursor", "pointer").
		Style("background", "var(--accent)").
		Style("color", "var(--accent-text)").
		Text("Open").
		OnClick(func(ctx app.Context, e app.Event) {
			p.openPendingProjectFile(ctx)
		})
	return app.Div().
		Attr("data-projectfile-confirmation", "open").
		Body(
			app.Div().Body(lines...),
			app.Div().
				Style("display", "flex").
				Style("justify-content", "flex-end").
				Style("gap", "8px").
				Style("margin-top", "6px").
				Body(
					app.Button().
						Style("padding", "4px 12px").
						Style("font-size", "13px").
						Style("cursor", "pointer").
						Text("Cancel").
						OnClick(func(ctx app.Context, e app.Event) {
							p.clearPickedProjectFile()
							ctx.Update()
						}),
					confirm,
				),
		)
}

// renderProjectFileIssues lists every problem of the file: its path in the
// document and what is wrong there.
func (p *Project) renderProjectFileIssues() app.UI {
	rows := make([]app.UI, 0, len(p.projectFileIssues))
	for _, issue := range p.projectFileIssues {
		path := issue.Path
		if path == "" {
			path = "(document)"
		}
		rows = append(rows, app.Li().
			Style("margin", "0 0 3px").
			Text(path+": "+issue.Message))
	}
	return app.Div().
		Attr("data-projectfile-issues", "true").
		Style("color", "var(--toast-warn-title)").
		Body(
			app.P().
				Style("margin", "0 0 4px").
				Text(p.projectFileDetail),
			app.Ul().Style("margin", "0").Style("padding-left", "18px").Body(rows...),
		)
}

// readProjectFile reads the picked file as bytes and calls done once. It is
// browser-only: the tests call pickProjectFile with the bytes directly.
func readProjectFile(file app.Value, done func(name string, data []byte, err error)) {
	reader := app.Window().Get("FileReader").New()
	var loaded, failed app.Func
	release := func() {
		loaded.Release()
		failed.Release()
	}
	loaded = app.FuncOf(func(app.Value, []app.Value) any {
		defer release()
		buffer := app.Window().Get("Uint8Array").New(reader.Get("result"))
		data := make([]byte, buffer.Length())
		app.CopyBytesToGo(data, buffer)
		done(file.Get("name").String(), data, nil)
		return nil
	})
	failed = app.FuncOf(func(app.Value, []app.Value) any {
		defer release()
		done("", nil, errors.New("the file cannot be read"))
		return nil
	})
	reader.Set("onload", loaded)
	reader.Set("onerror", failed)
	reader.Call("readAsArrayBuffer", file)
}

// saveProjectFile hands bytes to the browser as a download under name: a Blob
// and an anchor with the download attribute.
func saveProjectFile(name string, data []byte) {
	window := app.Window()
	array := window.Get("Uint8Array").New(len(data))
	app.CopyBytesToJS(array, data)
	blob := window.Get("Blob").New([]any{array}, map[string]any{"type": "application/json"})
	url := window.Get("URL").Call("createObjectURL", blob)
	document := window.Get("document")
	anchor := document.Call("createElement", "a")
	anchor.Set("href", url)
	anchor.Set("download", name)
	document.Get("body").Call("appendChild", anchor)
	anchor.Call("click")
	document.Get("body").Call("removeChild", anchor)
	window.Get("URL").Call("revokeObjectURL", url)
}
