package project

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/savedstates"
	"github.com/kipitix/growscada/internal/server/interface/ui/toast"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// The Project mode's deployment state (task 35, part 5; task 85_4): the
// Deployment the project runs and the saved state it came from, the Deployments
// history, Discard to the last saved state and Revert to the running
// Deployment. A Deploy makes a saved state the running one, so the panel's
// Deploy button opens the saved states, narrowed by a label (task 85_5); the
// Deployment itself is Operation's.

// loadDeployments (re)loads the Deployments the dialog lists, newest first.
func (p *Project) loadDeployments(ctx app.Context) {
	if p.content == nil {
		p.deployments, p.deploymentsLoaded = nil, false
		return
	}
	uiutil.LoadOfProject(p.compoCtx, &p.deploymentsReloader, p.projectContent,
		func(c context.Context, pc *apiclient.ProjectClient) ([]apiv0.DeploymentSummaryResponse, error) {
			return pc.Deployments(c)
		},
		func(ctx app.Context, deployments []apiv0.DeploymentSummaryResponse) {
			p.deployments, p.deploymentsLoaded = deployments, true
		}, p.loadDeployments)
}

// openDeploymentsPage shows the Deployments page, read afresh: the history
// and the saved states a Deploy chooses from, with the labels that filter
// offers. The page is available even before the first Deploy, where its history
// is empty (task 36, task 85_4; task 101).
func (p *Project) openDeploymentsPage(ctx app.Context) {
	p.selectDeployment(ctx, 0)
	p.loadDeployments(ctx)
	p.loadDeploySavedStates(ctx)
	p.loadHistoryLabels(ctx)
	p.loadDeploy(ctx)
	p.enterScreen(screenDeployments)
	ctx.Update()
}

// closeDeploymentsPage returns from the page to the scenes, forgetting the
// row whose document it showed.
func (p *Project) closeDeploymentsPage() {
	p.clearDeploymentSelection()
	if p.screen == screenDeployments {
		p.closeScreen()
	}
}

// clearDeploymentSelection forgets the row whose document was shown.
func (p *Project) clearDeploymentSelection() {
	p.selectedDeployment = 0
	p.deploymentDetail, p.deploymentDetailLoaded = apiv0.DeploymentResponse{}, false
}

// selectDeployment shows the document of the Deployment number (0: none) as a
// summary for comparison. A response of a row no longer selected is dropped.
func (p *Project) selectDeployment(ctx app.Context, number int) {
	p.selectedDeployment = number
	p.deploymentDetail, p.deploymentDetailLoaded = apiv0.DeploymentResponse{}, false
	if number == 0 || p.content == nil {
		return
	}
	callContent(p, func(c context.Context, pc *apiclient.ProjectClient) (apiv0.DeploymentResponse, error) {
		return pc.DeploymentByNumber(c, number)
	}, func(ctx app.Context, detail apiv0.DeploymentResponse) {
		if p.selectedDeployment != number {
			return
		}
		p.deploymentDetail, p.deploymentDetailLoaded = detail, true
		ctx.Update()
	}, nil)
}

// isCurrentDeployment reports whether number is the Deployment the project runs.
// The Deployment state is the truth; the list is the fallback while it has not
// answered, so the mark agrees with the history.
func (p *Project) isCurrentDeployment(number int) bool {
	if p.deployed {
		return p.deployment.Number == number
	}
	return len(p.deployments) > 0 && p.deployments[0].Number == number
}

// loadDeploy (re)loads the Deployment the project runs: the saved state it came
// from is what tells the Deploy window which of its rows is running. A failed
// read is not "not deployed": deploymentFailed makes the mode say the running
// saved state cannot be checked rather than offer it for Deploy (task 72_4;
// task 85_4).
func (p *Project) loadDeploy(ctx app.Context) {
	if p.content == nil {
		p.deployment, p.deployed, p.deploymentLoaded, p.deploymentFailed = apiv0.DeploymentResponse{}, false, false, false
		return
	}
	if !p.deployReloader.Start() {
		return
	}
	content := p.content
	uiutil.Do(p.compoCtx, func(c context.Context) (apiclient.DeploymentState, error) {
		return content.Deployment(c)
	}, func(ctx app.Context, state apiclient.DeploymentState, err error) {
		rerun := p.deployReloader.Done()
		switch {
		case content != p.content:
			// A response of the project left: it says nothing of the one shown.
			rerun = true
		case err != nil:
			p.deploymentFailed = true
			uiutil.ShowError(ctx, err)
		default:
			p.deployment, p.deployed, p.deploymentLoaded, p.deploymentFailed = state.Deployment, state.Deployed, true, false
		}
		if rerun {
			p.loadDeploy(ctx)
		}
	})
}

// ── The Deploy window (task 85_5; ADR 0021, ADR 0025) ───────────────────────
//
// The window lists the saved states of the Draft, newest first, and makes one
// of them the running Deployment. The label filter is the server's:
// GET …/saved-states?label=<id>, so the same filter serves growctl and Bruno.

// deployListKey names the list the window shows: the project and the label the
// filter states. The answer of another project or another label is dropped and
// the list reruns (uiutil.LoadFor).
type deployListKey struct {
	content *apiclient.ProjectClient
	label   uuid.UUID
}

// loadDeploySavedStates (re)loads the saved states the window lists: every
// one, or the ones the chosen label marks. The list is the Project's, so a 404
// is the Project's absence and goes to the switcher like the history's
// (task 85_5).
func (p *Project) loadDeploySavedStates(ctx app.Context) {
	if p.content == nil {
		p.deploySavedStates, p.deploySavedStatesLoaded = nil, false
		return
	}
	uiutil.LoadForGone(ctx, &p.deploySavedStatesReloader,
		func() deployListKey { return deployListKey{content: p.content, label: p.deployLabel} },
		func(c context.Context, k deployListKey) ([]apiv0.SavedStateResponse, error) {
			if k.content == nil {
				return nil, nil
			}
			if k.label == uuid.Nil {
				return k.content.SavedStates(c)
			}
			return k.content.SavedStatesByLabel(c, k.label)
		},
		func(ctx app.Context, _ deployListKey, savedStates []apiv0.SavedStateResponse) {
			p.deploySavedStates, p.deploySavedStatesLoaded = savedStates, true
		},
		func(ctx app.Context, k deployListKey) {
			if k.content != nil {
				ctx.NewActionWithValue(uiutil.ActionProjectGone, k.content.ID())
			}
		}, p.loadDeploySavedStates)
}

// setDeployLabel narrows the window to the saved states the label marks; the
// zero UUID asks for all of them.
func (p *Project) setDeployLabel(ctx app.Context, labelID uuid.UUID) {
	if labelID == p.deployLabel {
		return
	}
	p.deployLabel = labelID
	p.loadDeploySavedStates(ctx)
	ctx.Update()
}

// resetDeployLabelIfGone drops a filter whose label was deleted elsewhere: the
// menu no longer offers it, so the window shows every saved state again.
func (p *Project) resetDeployLabelIfGone(ctx app.Context) {
	if p.deployLabel == uuid.Nil {
		return
	}
	for _, label := range p.historyLabels {
		if label.ID == p.deployLabel {
			return
		}
	}
	p.deployLabel = uuid.Nil
	if p.screen == screenDeployments {
		p.loadDeploySavedStates(ctx)
	}
}

// isRunningSavedState reports whether number is the saved state the running
// Deployment came from. A Deployment from a file, or one made before saved
// states were deployed, matches none (task 85_4); neither does any saved state
// while the Deployment cannot be read: the window says so rather than mark a
// row from a stale answer (task 85_5).
func (p *Project) isRunningSavedState(number int) bool {
	return !p.deploymentFailed && p.deployed && p.deployment.SavedStateNumber != nil &&
		*p.deployment.SavedStateNumber == number
}

// deploySavedState makes saved state number the running Deployment, after a
// modal confirmation (task 101). Success reloads the window and the Deployment;
// the server's refusal (nothing to deploy, a saved state gone) is a toast.
func (p *Project) deploySavedState(ctx app.Context, number int) {
	if p.content == nil || p.deploying || p.loadingSavedState != 0 {
		return
	}
	p.confirm = uiutil.Confirm{
		Open:    true,
		Forward: true,
		Label:   "Deploy",
		Title:   fmt.Sprintf("Make saved state %d the running one?", number),
		Message: "Operation switches to it.",
		OnConfirm: func(ctx app.Context) {
			p.confirm = uiutil.Confirm{}
			p.doDeploySavedState(p.compoCtx, number)
		},
		OnCancel: func(ctx app.Context) {
			p.confirm = uiutil.Confirm{}
			ctx.Update()
		},
	}
	if p.mounted {
		p.compoCtx.Update()
	}
}

// doDeploySavedState performs the Deploy the confirmation asked for.
func (p *Project) doDeploySavedState(ctx app.Context, number int) {
	if p.content == nil || p.deploying || p.loadingSavedState != 0 {
		return
	}
	p.deploying = true
	callContent(p, func(c context.Context, pc *apiclient.ProjectClient) (apiv0.DeployResponse, error) {
		return pc.DeploySavedState(c, number)
	}, func(ctx app.Context, deployed apiv0.DeployResponse) {
		p.deploying = false
		ctx.NewActionWithValue(toast.ActionAdd, toast.Problem{Problem: apiv0.Problem{
			Title:  fmt.Sprintf("Saved state %d deployed", number),
			Detail: fmt.Sprintf("Deployment %d is running", deployed.Number),
		}})
		p.loadDeploySavedStates(ctx)
		p.loadDeploy(ctx)
		if p.screen == screenDeployments {
			p.loadDeployments(ctx)
		}
		ctx.Update()
	}, func(ctx app.Context, err error) {
		p.deploying = false
		if nothingToDeploy(err) {
			// Another tab deployed it meanwhile: the list is right, the
			// request was not (task 72_6).
			ctx.NewActionWithValue(toast.ActionAdd, toast.Problem{Problem: apiv0.Problem{
				Title:  "This saved state is running already",
				Detail: "The project runs it: nothing to deploy.",
			}})
		} else {
			uiutil.ShowError(ctx, err)
		}
		p.loadDeploySavedStates(ctx)
		p.loadDeploy(ctx)
		ctx.Update()
	})
}

// nothingToDeploy reports the server's refusal of a Deploy of the saved state
// the project runs already. The Problem carries no code, so its detail names
// it.
func nothingToDeploy(err error) bool {
	var statusErr *apiclient.StatusError
	return errors.Is(err, apiclient.ErrConflict) && errors.As(err, &statusErr) &&
		strings.Contains(statusErr.Problem.Detail, "Nothing to deploy")
}

// renderDeploySavedStates is the second half of the list: the saved states a
// Deploy chooses from — each drawn as the saved states page draws one, with the
// Deploy itself in place of the load (task 85_5, task 101, task 104) — under the
// label filter and the warning of a running Deployment no saved state made.
func (p *Project) renderDeploySavedStates() app.UI {
	rows := []app.UI{}
	switch {
	case p.deploymentFailed:
		// The Deployment could not be read: the list is the Engineering node's
		// and stays, but which saved state runs cannot be checked.
		rows = append(rows, app.P().
			Attr("data-saved-state-running-unknown", "true").
			Style("margin", "0 0 6px").
			Style("color", "var(--toast-warn-title)").
			Text("The running saved state cannot be checked: the Deployment of the project cannot be read."))
	case p.deployed && p.deployment.SavedStateNumber == nil:
		rows = append(rows, app.P().
			Attr("data-saved-state-running-deployment", "true").
			Style("margin", "0 0 6px").
			Style("color", "var(--toast-warn-title)").
			Text(fmt.Sprintf("Running Deployment %d (no saved state): choose a saved state to deploy.",
				p.deployment.Number)))
	}
	switch {
	case !p.deploySavedStatesLoaded:
		rows = append(rows, deploymentsHint("Loading saved states…"))
	case len(p.deploySavedStates) == 0 && p.deployLabel != uuid.Nil:
		rows = append(rows, deploymentsHint("No saved state carries this label."))
	case len(p.deploySavedStates) == 0:
		rows = append(rows, deploymentsHint("Nothing saved yet. Save the Draft first: a saved state is what gets deployed."))
	default:
		for _, saved := range p.deploySavedStates {
			rows = append(rows, p.renderDeployRow(saved))
		}
	}
	return app.Div().
		Attr("data-deploy-saved-states", "true").
		Style("margin-top", "12px").
		Style("padding-top", "10px").
		Style("border-top", "1px solid var(--border)").
		Body(
			app.Div().
				Style("display", "flex").
				Style("flex-wrap", "wrap").
				Style("align-items", "center").
				Style("gap", "8px").
				Style("margin-bottom", "6px").
				Body(
					app.Span().
						Attr("data-deploy-saved-states-title", "true").
						Style("font-size", "13px").
						Style("font-weight", "600").
						Text("Deploy a saved state"),
					app.Span().Style("flex", "1"),
					p.renderDeployLabelFilter(),
				),
			app.Div().Body(rows...),
		)
}

// renderDeployLabelFilter is the window's header: the label the list is
// narrowed to. An Organization without labels has no filter, and says how to
// make one; while the labels are on their way the header claims neither, so a
// slow read never passes for an empty list (task 85_5).
func (p *Project) renderDeployLabelFilter() app.UI {
	switch {
	case !p.historyLabelsLoaded:
		return app.Div()
	case len(p.historyLabels) == 0:
		return app.Div().
			Attr("data-deploy-no-labels", "true").
			Style("display", "flex").
			Style("align-items", "center").
			Style("gap", "6px").
			Style("font-size", "12px").
			Style("color", "var(--text-muted)").
			Body(
				app.Span().Text("No labels yet"),
				rowButton("Manage labels", "", true, "Open the Labels page",
					func(ctx app.Context) { p.manageLabels(ctx) },
					app.EventScope("deploy-manage-labels")).
					Attr("data-deploy-manage-labels", "true"),
			)
	}
	options := []app.UI{
		app.Option().Value("").Selected(p.deployLabel == uuid.Nil).Text("All labels"),
	}
	for _, label := range p.historyLabels {
		options = append(options, app.Option().
			Value(label.ID.String()).
			Selected(label.ID == p.deployLabel).
			Text(label.Name))
	}
	return app.Div().
		Attr("data-deploy-filter", "true").
		Style("display", "flex").
		Style("align-items", "center").
		Style("gap", "6px").
		Body(
			app.Span().
				Style("font-size", "12px").
				Style("color", "var(--text-muted)").
				Text("Label:"),
			app.Select().
				Attr("data-deploy-label", "true").
				Style("font-size", "12px").
				Style("background", "var(--input-bg)").
				Style("color", "var(--text)").
				Style("border", "1px solid var(--border-input)").
				OnChange(func(ctx app.Context, e app.Event) {
					p.setDeployLabel(ctx, uiutil.ParseID(ctx.JSSrc().Get("value").String()))
				}, app.EventScope("deploy-label")).
				Body(options...),
		)
}

// renderDeployRow is one saved state a Deploy chooses from, a row as the saved
// states page draws them (task 104): the time it was saved, its number and
// title with its labels, the author, and the Deploy the running one does not
// offer. Its project file is downloaded from the saved states page.
func (p *Project) renderDeployRow(saved apiv0.SavedStateResponse) app.UI {
	number := fmt.Sprint(saved.Number)
	details := []app.UI{
		app.Span().
			Attr("data-deploy-saved-state-title", number).
			Style("font-size", "13px").
			Text(fmt.Sprintf("#%d %s", saved.Number, saved.Title)),
	}
	if len(saved.Labels) > 0 {
		chips := []app.UI{}
		for _, label := range saved.Labels {
			chips = append(chips, savedstates.LabelChip(label))
		}
		details = append(details, app.Div().
			Style("display", "flex").
			Style("flex-wrap", "wrap").
			Style("gap", "4px").
			Style("margin-top", "2px").
			Body(chips...))
	}

	controls := []app.UI{}
	if p.isRunningSavedState(saved.Number) {
		controls = append(controls, app.Span().
			Attr("data-saved-state-running", number).
			Style("padding", "1px 7px").
			Style("font-size", "11px").
			Style("font-weight", "600").
			Style("color", "var(--accent)").
			Text("Running"))
	} else {
		controls = append(controls, rowButton("Deploy", "accent", !(p.deploying || p.loadingSavedState != 0),
			"Make this saved state the running Deployment",
			func(ctx app.Context) { p.deploySavedState(ctx, saved.Number) },
			app.EventScope("deploy/"+number)).
			Attr("data-saved-state-deploy", number))
	}

	return app.Div().
		Attr("data-saved-state-deploy-row", number).
		Style("display", "flex").
		Style("flex-wrap", "wrap").
		Style("align-items", "center").
		Style("gap", "10px").
		Style("padding", "6px 4px").
		Style("border-bottom", "1px solid var(--border)").
		Body(
			app.Span().
				Attr("data-deploy-saved-state-time", number).
				Style("font-size", "11px").
				Style("color", "var(--text-muted)").
				Style("width", "118px").
				Style("flex-shrink", "0").
				Text(uiutil.FormatTime(saved.CreatedAt)),
			app.Div().Style("flex", "1").Style("min-width", "0").Body(details...),
			app.Span().
				Attr("data-deploy-saved-state-author", number).
				Style("font-size", "11px").
				Style("color", "var(--text-muted)").
				Text(saved.Author),
			app.Span().Style("display", "flex").Style("gap", "4px").Body(controls...),
		)
}

// loadSavedState makes the saved state number the Draft (task 84), after a
// modal confirmation when the Draft holds unsaved changes: the load clears the
// undo stack, so the change is not one to take back (task 101).
func (p *Project) loadSavedState(ctx app.Context, number int) {
	if p.content == nil || p.deploying || p.loadingSavedState != 0 {
		return
	}
	if p.waitMoves(ctx, func(ctx app.Context) { p.loadSavedState(ctx, number) }) {
		return
	}
	if !p.hasUnsavedChanges() {
		p.doLoadSavedState(ctx, number)
		return
	}
	p.confirm = uiutil.Confirm{
		Open:    true,
		Label:   fmt.Sprintf("Load saved state %d", number),
		Title:   "Replace the unsaved changes of this project?",
		Message: fmt.Sprintf("The Draft becomes what saved state %d holds. The undo stack is cleared, so the change cannot be taken back.", number),
		OnConfirm: func(ctx app.Context) {
			p.confirm = uiutil.Confirm{}
			p.doLoadSavedState(p.compoCtx, number)
		},
		OnCancel: func(ctx app.Context) {
			p.confirm = uiutil.Confirm{}
			ctx.Update()
		},
	}
	if p.mounted {
		p.compoCtx.Update()
	}
}

// doLoadSavedState performs the reset the confirmation asked for: one
// transaction of the Draft, which the answer states.
func (p *Project) doLoadSavedState(ctx app.Context, number int) {
	if p.content == nil || p.loadingSavedState != 0 {
		return
	}
	p.loadingSavedState = number
	mark := p.markDraft()
	callContent(p, func(c context.Context, pc *apiclient.ProjectClient) (apiv0.LoadSavedStateResponse, error) {
		return pc.LoadSavedState(c, number)
	}, func(ctx app.Context, loaded apiv0.LoadSavedStateResponse) {
		p.loadingSavedState = 0
		p.observeDraftVersion(mark, loaded.Version)
		// The loaded content is a saved state's, so the server answers a clean
		// Draft whichever saved state it was; the flag is reread with the
		// content (ADR 0016, amendment 2026-11-16).
		p.reloadDraftContent(ctx) // a load clears the stack (ADR 0017)
		p.showLoadWarnings(ctx, loaded.Warnings)
		p.closeHistory()
		ctx.NewActionWithValue(toast.ActionAdd, toast.Problem{Problem: apiv0.Problem{
			Title: fmt.Sprintf("Saved state %d loaded", number),
		}})
		ctx.Update()
	}, func(ctx app.Context, err error) {
		p.loadingSavedState = 0
		uiutil.ShowError(ctx, err)
		p.loadDraftState(ctx)
		p.loadDraftChanges(ctx)
		ctx.Update()
	})
}

// reloadDraftContent rereads what a load of a saved state replaced: the
// Draft's content, its Version and stack, the history and the running
// Deployment. The
// Scenes carry the Widgets of the selected one; the events do the same, but a
// reset is rare and the screen should not wait for them (task 72_6).
func (p *Project) reloadDraftContent(ctx app.Context) {
	// The whole content was replaced: the Scene list is the truth whatever
	// Version it states, and it rereads the Widgets of the selected Scene
	// (setScenes, task 72_6).
	p.contentReplacements++
	p.loadScenes(ctx)
	p.loadTags(ctx)
	p.loadImports(ctx)
	p.loadWidgetTypes(ctx)
	p.loadDraftState(ctx) // its Version and whether the new content is a saved state's
	p.loadDraftChanges(ctx)
	p.loadSavedStates(ctx)
	p.loadDeploy(ctx)
}

// showLoadWarnings tells what a load of a saved state could not restore: the
// saved states of Libraries this server does not have went with the widgets of
// their types (task 71, task 84).
func (p *Project) showLoadWarnings(ctx app.Context, warnings []apiv0.DiscardWarningResponse) {
	if len(warnings) == 0 {
		return
	}
	parts := make([]string, len(warnings))
	for i, warning := range warnings {
		parts[i] = fmt.Sprintf("library %s saved state %d: %d widgets dropped",
			warning.LibraryID, warning.SavedState, warning.DroppedWidgets)
	}
	ctx.NewActionWithValue(toast.ActionAdd, toast.Problem{Problem: apiv0.Problem{
		Title:  "Restored without some Library Imports",
		Detail: strings.Join(parts, "; "),
	}})
}

// renderDeployUnknown is the panel's word on a Deployment it could not read: a
// failed read is not "not deployed", and without it the panel says nothing
// while the Deploy window refuses to name the running saved state (task 72_4;
// task 91). It is a warning, not the neutral state the panel no longer names.
func (p *Project) renderDeployUnknown() app.UI {
	if !p.deploymentFailed {
		return app.Span().Style("display", "none")
	}
	return app.Span().
		Attr("data-deploy-unknown", "true").
		Style("font-size", "12px").
		Style("color", "var(--toast-warn-title)").
		Text("Deployment unknown")
}

// renderDeployBar is the project's panel (task 91, task 98, task 101): the way
// back, Undo and Redo, the saved states marked with a yellow dot while the Draft
// pages the mode shows above the scenes — Imports, Scenes and Tags — lit by the
// page the mode is on, and then the project's other actions. The order is the
// Library's header's, so the two modes read alike: back, the Draft's stack, its
// history, the screens, the rest. On a phone the panel wraps onto two rows, as
// the Library's header does — the right actions last —, so every icon stays
// reachable.
func (p *Project) renderDeployBar() app.UI {
	busy := p.deploying || p.loadingSavedState != 0

	left := []app.UI{
		p.renderBackButton(),
		uiutil.BarDivider(),
		p.renderDraftChangesBar(),
		p.renderDeployUnknown(),
		uiutil.BarDivider(),
		p.renderSavedStatesButton(),
		uiutil.BarDivider(),
		p.pageButton("tags", uiutil.IconTags(), p.tagsButtonTitle(),
			p.screen == screenTags, !busy, func(ctx app.Context) { p.toggleTags(ctx) }),
		p.pageButton("imports", uiutil.IconImport(), p.importsButtonTitle(),
			p.screen == screenImports, !busy, func(ctx app.Context) { p.toggleImports(ctx) }),
		p.pageButton("devices", uiutil.IconDevices(), p.devicesButtonTitle(),
			p.screen == screenDevices, !busy, func(ctx app.Context) { p.toggleDevices(ctx) }),
		p.pageButton("environments", uiutil.IconEnvironments(), p.environmentsButtonTitle(),
			p.screen == screenEnvironments, !busy, func(ctx app.Context) { p.toggleEnvironments(ctx) }),
	}
	left = append(left, p.renderScenesSlot(busy)...)
	right := []app.UI{
		uiutil.BarDivider(),
		p.pageButton("deployments", uiutil.IconLayers(), p.deploymentsButtonTitle(),
			p.screen == screenDeployments, !busy,
			func(ctx app.Context) { p.toggleDeployments(ctx) }),
	}

	body := []app.UI{
		app.Div().
			Attr("data-panel-left", "true").
			Body(left...),
		app.Div().
			Attr("data-panel-right", "true").
			Body(right...),
	}

	return app.Div().
		Attr("data-deploy-bar", "true").
		Body(body...)
}

// renderScenesSlot is the panel's Scenes action: the button while no Scene is
// open — the way to the list from the mode's other pages — and, once a Scene is
// open and the scenes are shown, the four pages of that Scene in its place, the
// button gone (task 105).
func (p *Project) renderScenesSlot(busy bool) []app.UI {
	if p.screen == screenScenes && p.selectedSceneID != uuid.Nil {
		return []app.UI{p.renderSceneTabs()}
	}
	return []app.UI{p.pageButton("scenes", uiutil.IconScenes(), p.scenesButtonTitle(),
		p.screen == screenScenes && p.selectedSceneID == uuid.Nil, !busy,
		func(ctx app.Context) { p.toggleScenes(ctx) })}
}

// renderBackButton is the panel's single way back (task 84, task 91): from the
// saved states to the screen they were opened from, from the Imports and Tags
// pages to the scenes, from the scenes to the selection page. Every screen
// above the scenes closes the same way, as the name step of the navigation line
// does; Root owns the page and a mode nothing wired shows no arrow. The
// project's name is not repeated beside it (task 98).
func (p *Project) renderBackButton() app.UI {
	if p.screen != screenScenes {
		return uiutil.PanelBackArrow(p.panelBackTitle(), func(ctx app.Context, e app.Event) {
			p.closeScreen()
		})
	}
	if p.selectedSceneID != uuid.Nil {
		// Inside a Scene the arrow goes one level up: a page to the details,
		// the details to the list (task 101).
		title := "Back to the details"
		if p.sceneShown() == sceneDetails {
			title = "Back to the scenes"
		}
		return uiutil.PanelBackArrow(title, func(ctx app.Context, e app.Event) {
			p.closeSceneScreen(ctx)
		})
	}
	var back func(ctx app.Context, e app.Event)
	if p.OnBack != nil {
		back = func(ctx app.Context, e app.Event) { p.OnBack() }
	}
	return uiutil.PanelBackArrow("Back to the projects", back)
}

// panelBackTitle is the hover text of the panel's single back arrow: on a phone
// it names the pane it closes (the details of a Tag or of an imported Library),
// otherwise the page it returns to (task 102, task 103).
func (p *Project) panelBackTitle() string {
	if p.screen == screenSavedStates {
		return "Back to " + p.historyReturnName()
	}
	if p.compact {
		switch p.screen {
		case screenTags:
			if p.tagsScreen == tagsDetails && (p.creatingTag || p.selectedTagID != uuid.Nil) {
				return "Back to the tags"
			}
		case screenImports:
			if p.importsScreen == importsDetails && p.importLibraryID != uuid.Nil {
				return "Back to the libraries"
			}
		case screenDevices:
			if p.devicesScreen == devicesDetails && (p.creatingDevice || p.selectedDeviceID != uuid.Nil) {
				return "Back to the devices"
			}
		case screenEnvironments:
			if p.environmentsScreen == environmentsDetails && (p.creatingEnvironment || p.selectedEnvironmentID != uuid.Nil) {
				return "Back to the environments"
			}
		}
	}
	return "Back to the scenes"
}

// historyReturnName is where the saved states return to when they close: the
// scenes, or the page Save was pressed on (task 98).
func (p *Project) historyReturnName() string {
	switch p.historyReturnsTo {
	case screenImports:
		return "Imports"
	case screenTags:
		return "Tags"
	case screenDevices:
		return "Devices"
	case screenEnvironments:
		return "Environments"
	case screenDeployments:
		return "Deployments"
	}
	return "the Draft"
}

// importsButtonTitle is the Imports button's hover text: the page it opens, or
// the way back to the scenes while it is shown (task 98).
func (p *Project) importsButtonTitle() string {
	if p.screen == screenImports {
		return "Close the Imports page"
	}
	return "The libraries the project imports"
}

// deploymentsButtonTitle is the Deployments button's hover text (task 101): the
// page it opens, or the way back to the scenes while it is shown.
func (p *Project) deploymentsButtonTitle() string {
	if p.screen == screenDeployments {
		return "Close the Deployments page"
	}
	return "The Deployments of the project, and the saved state to deploy"
}

// scenesButtonTitle is the Scenes button's hover text (task 101, task 105): the
// button stands while no Scene is open on the Scenes screen, and on the other
// screens as the way back to them.
func (p *Project) scenesButtonTitle() string {
	return "The scenes of the project"
}

// tagsButtonTitle is the Tags button's hover text (task 98).
func (p *Project) tagsButtonTitle() string {
	if p.screen == screenTags {
		return "Close the Tags page"
	}
	return "The Tags of the project"
}

// devicesButtonTitle is the Devices button's hover text (task 66_2).
func (p *Project) devicesButtonTitle() string {
	if p.screen == screenDevices {
		return "Close the Devices page"
	}
	return "The Devices of the project"
}

// environmentsButtonTitle is the Environments button's hover text (task 66_3).
func (p *Project) environmentsButtonTitle() string {
	if p.screen == screenEnvironments {
		return "Close the Environments page"
	}
	return "The Environments of the project"
}

// panelButton is one of the panel's actions: an icon button, its title the
// accessible name, its handler scoped to what it opens (task 91).
func (p *Project) panelButton(scope string, icon app.UI, title string, enabled bool, onClick func(app.Context)) app.UI {
	return uiutil.PanelButton(icon, enabled, title,
		func(ctx app.Context, e app.Event) { onClick(ctx) }, app.EventScope(scope))
}

// pageButton is one of the panel's page toggles — the Imports, the Scenes and
// the Tags of the project (task 98, task 101): a panel button lit by the accent
// while its page is shown, as the Library's screen tabs are lit. Its press
// opens the page or, for the Imports and the Tags, closes it again;
// aria-pressed names the page the mode is on, as the tabs of a type do.
func (p *Project) pageButton(scope string, icon app.UI, title string, active, enabled bool, onClick func(app.Context)) app.UI {
	kind := ""
	if active {
		kind = "accent"
	}
	return uiutil.PanelButtonKind(icon, kind, enabled, title,
		func(ctx app.Context, e app.Event) { onClick(ctx) }, app.EventScope(scope)).
		Attr("aria-pressed", uiutil.BoolAttr(active))
}

// renderDeploymentsPage is the project's one page about deployments (task 36,
// ADR 0014; task 85_4, task 85_5; task 101; task 104), drawn as the saved
// states page is: a bar with the title, then one list — the Deployments the
// project ran, newest first, with the summary of the selected one, and the
// saved states a Deploy chooses from. One button and one page, since a Deploy
// and the history of Deploys are two halves of one question: what does the
// project run, and what could it run.
func (p *Project) renderDeploymentsPage() app.UI {
	return app.Div().
		Attr("data-deployments-page", "true").
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("flex", "1").
		Style("min-height", "0").
		Body(
			app.Div().
				Attr("data-deployments-bar", "true").
				Style("display", "flex").
				Style("flex-wrap", "wrap").
				Style("align-items", "center").
				Style("gap", "8px").
				Style("padding", "6px 10px").
				Style("border-bottom", "1px solid var(--border)").
				Body(
					app.Span().
						Attr("data-deployments-title", "true").
						Style("font-size", "13px").
						Style("font-weight", "600").
						Text("Deployments"),
				),
			app.Div().
				Attr("data-deployments-list", "true").
				Style("flex", "1").
				Style("min-height", "0").
				Style("overflow-y", "auto").
				Style("padding", "4px 10px").
				Body(
					p.renderDeploymentsHistory(),
					p.renderDeploySavedStates(),
				),
		)
}

// deploymentsHint is the list's word while it has no row to draw: loading, or
// a project never deployed.
func deploymentsHint(text string) app.UI {
	return app.Div().
		Style("padding", "8px").
		Style("color", "var(--text-muted)").
		Text(text)
}

// renderDeploymentsHistory is the first half of the list: the Deployments of
// the project, newest first, with the summary of the selected one.
func (p *Project) renderDeploymentsHistory() app.UI {
	rows := []app.UI{}
	switch {
	case !p.deploymentsLoaded:
		rows = append(rows, deploymentsHint("Loading deployments…"))
	case len(p.deployments) == 0:
		rows = append(rows, deploymentsHint("The project has not been deployed yet."))
	default:
		for _, deployment := range p.deployments {
			rows = append(rows, p.renderDeploymentRow(deployment))
		}
	}
	if p.selectedDeployment != 0 {
		rows = append(rows, p.renderDeploymentSummary())
	}
	return app.Div().
		Attr("data-deployments-history", "true").
		Body(rows...)
}

// renderDeploymentRow is one Deployment of the list, a row as the saved states
// page draws them (task 104): the time it was deployed, its number and why, the
// saved state it came from, the running one marked, and that Deployment's
// document as a download.
func (p *Project) renderDeploymentRow(deployment apiv0.DeploymentSummaryResponse) app.UI {
	number := fmt.Sprint(deployment.Number)
	details := []app.UI{
		app.Span().
			Attr("data-deployment-cause", number).
			Style("font-size", "13px").
			Text(fmt.Sprintf("#%d · %s", deployment.Number,
				uiutil.DeploymentCauseText(deployment.Cause, deployment.RolledBackFrom))),
	}
	if deployment.SavedStateNumber != nil {
		details = append(details, app.Span().
			Style("margin-left", "8px").
			Style("font-size", "11px").
			Style("color", "var(--text-muted)").
			Text(fmt.Sprintf("Saved state #%d", *deployment.SavedStateNumber)))
	}
	if p.isCurrentDeployment(deployment.Number) {
		details = append(details, app.Span().
			Attr("data-deployment-current", "true").
			Style("margin-left", "8px").
			Style("font-size", "11px").
			Style("font-weight", "600").
			Style("color", "var(--accent)").
			Text("current"))
	}
	download := uiutil.IconButton(uiutil.IconDownload(), "", true,
		fmt.Sprintf("Download deployment %d as a project file", deployment.Number),
		uiutil.ButtonRow,
		func(ctx app.Context, e app.Event) {
			e.Call("stopPropagation")
			e.StopImmediatePropagation()
			p.downloadDeploymentProjectFile(ctx, deployment.Number)
		}, app.EventScope("download-deployment/"+number)).
		Attr("data-deployment-download", number)
	row := app.Div().
		Attr("data-deployment-row", number).
		Style("display", "flex").
		Style("flex-wrap", "wrap").
		Style("align-items", "center").
		Style("gap", "10px").
		Style("padding", "6px 4px").
		Style("border-bottom", "1px solid var(--border)").
		Style("cursor", "pointer").
		Body(
			app.Span().
				Attr("data-deployment-time", number).
				Style("font-size", "11px").
				Style("color", "var(--text-muted)").
				Style("width", "118px").
				Style("flex-shrink", "0").
				Text(formatDeployedAt(deployment.DeployedAt)),
			app.Div().Style("flex", "1").Style("min-width", "0").Body(details...),
			app.Span().Style("display", "flex").Style("gap", "4px").Body(download),
		).
		OnClick(func(ctx app.Context, e app.Event) {
			p.selectDeployment(ctx, deployment.Number)
			ctx.Update()
		})
	if p.selectedDeployment == deployment.Number {
		row = row.
			Style("background", "var(--bg-elevated)").
			Style("font-weight", "600")
	}
	return row
}

// renderDeploymentSummary is the selected Deployment's document as counts, for
// comparison with what the project runs.
func (p *Project) renderDeploymentSummary() app.UI {
	if !p.deploymentDetailLoaded {
		return app.P().
			Style("margin", "8px 0 0").
			Style("color", "var(--text-muted)").
			Text(fmt.Sprintf("Loading deployment %d…", p.selectedDeployment))
	}
	detail := p.deploymentDetail
	widgets := 0
	for _, scene := range detail.Content.Scenes {
		widgets += len(scene.Widgets)
	}
	cause := fmt.Sprintf("Deployment %d · %s · %s",
		detail.Number, formatDeployedAt(detail.DeployedAt), uiutil.DeploymentCauseText(detail.Cause, detail.RolledBackFrom))
	if detail.SavedStateNumber != nil {
		cause += fmt.Sprintf(" · Saved state #%d", *detail.SavedStateNumber)
	}
	return app.Div().
		Attr("data-deployment-summary", "true").
		Style("margin", "0").
		Style("padding", "8px 4px").
		Style("border-bottom", "1px solid var(--border)").
		Body(
			app.P().
				Style("margin", "0 0 4px").
				Text(cause),
			app.P().
				Style("margin", "0").
				Style("color", "var(--text-2)").
				Text(fmt.Sprintf("%d scenes, %d widgets, %d tags, %d devices, %d environments",
					len(detail.Content.Scenes), widgets, len(detail.Content.Tags),
					len(detail.Content.Devices), len(detail.Content.Environments))),
		)
}

// formatDeployedAt renders the deployment time of the contract (RFC 3339) for
// the badge; a value that does not parse is shown as it came.
func formatDeployedAt(value string) string {
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return value
	}
	return t.UTC().Format("2006-01-02 15:04 UTC")
}
