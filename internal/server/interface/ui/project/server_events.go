package project

import (
	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/eventlog"
)

// ── Server events ─────────────────────────────────────────────────────────────
//
// Every server-backed list of the Project mode is (re)loaded through a
// uiutil.Reloader, both after the user's own mutations and on server events
// (libraries, imports, scenes, widgets and tags changed by anyone — another tab,
// growctl, a Device); the new state of a Tag carried by tag_updated is applied
// without a reload. The events of the content are those of the stream of the
// project followed by the Bar (eventlog.Bar.SetProject), which may be another
// mode's: the events of another project are dropped. Editors merge fresh data field by field (edit_fields.go):
// a field the user has not edited follows the server, an unsaved edit is kept.

func (p *Project) handleServerEvents(ctx app.Context) {
	ctx.Handle(eventlog.ActionServerEvent, func(ctx app.Context, a app.Action) {
		ev, ok := a.Value.(apiv0.Event)
		if !ok || !eventlog.ForProject(a, p.projectID) {
			return
		}
		p.tags = eventlog.ApplyToTags(p.tags, ev)
		if ev.Type == eventlog.EventResync || ev.Type == eventlog.EventProjectResync {
			// Events were lost: the server may have gone back — the stack with
			// it, and the Tags and Environments it knew to exist are not to be
			// trusted either.
			p.draftVersions.Forget()
			p.tagVersions.Forget()
			p.deviceVersions.Forget()
			p.environmentVersions.Forget()
			p.loadDraftState(ctx)
			p.loadDraftChanges(ctx)
			// The tokens have no events of their own: a resync is when the
			// page learns what another tab did to them (task 66_2).
			p.loadDeviceTokens(ctx)
		}
		targets := eventlog.ReloadTargetsFor(ev)
		// A write of the Draft's content is one DraftChange (ADR 0017): the
		// undo and redo buttons follow the events, as the counts they show do.
		// The unsaved-changes flag follows every write of the content, the
		// Draft's own state (task 74).
		if targets.DraftChanged() {
			p.loadUnsavedChanges(ctx)
			p.loadDraftChanges(ctx)
		}
		if targets.Deploy {
			// A Deploy, a Rollback or a file deploy: the running Deployment and
			// the saved state it came from, which the window marks (task 72_4;
			// task 85_5). A write of the Draft changes neither.
			p.loadDeploy(ctx)
			if p.screen == screenDeployments {
				p.loadDeployments(ctx)
				p.loadDeploySavedStates(ctx)
			}
		}
		if targets.Libraries {
			p.loadLibraries(ctx)
		}
		if targets.LibraryImports {
			p.loadImports(ctx)
			p.loadWidgetTypes(ctx)
		}
		if targets.Scenes {
			p.loadScenes(ctx)
		}
		// The selected Scene's Widgets carry its version (and its own state
		// does not change with theirs); another Scene is reread for it.
		switch {
		case targets.WidgetsOf(p.selectedSceneID):
			p.loadWidgets(ctx)
		case targets.Scene != uuid.Nil:
			p.loadScene(ctx, targets.Scene)
		}
		if targets.Devices {
			p.loadDevices(ctx)
		}
		// The pairs of the Environment selected follow their events: the one
		// the event names, or all of them when it names none (task 66_3).
		if targets.Environments {
			p.loadEnvironments(ctx)
		}
		if targets.EnvironmentPairsOf(p.selectedEnvironmentID) {
			p.loadEnvironmentDevices(ctx)
		}
		if targets.Tags {
			p.loadTags(ctx)
		}
		if targets.SavedStates {
			p.loadSavedStates(ctx)
			p.loadUnsavedChanges(ctx) // a Save makes the Draft its saved state's content
			if p.screen == screenDeployments {
				p.loadDeploySavedStates(ctx) // the page lists the saved states too
			}
		}
		if eventlog.IsLabelEvent(ev.Type) {
			// The chips of the history and of the Deploy window, and the labels
			// its filter offers, follow a label of the Organization or one of
			// its assignments (task 85_3, task 85_5).
			p.loadHistoryLabels(ctx)
			if (ev.Type == apiv0.EventLabelAssigned || ev.Type == apiv0.EventLabelUnassigned) &&
				ev.ID == p.projectID.String() {
				p.loadSavedStates(ctx)
				if p.screen == screenDeployments {
					p.loadDeploySavedStates(ctx)
				}
			}
		}
	})
}
