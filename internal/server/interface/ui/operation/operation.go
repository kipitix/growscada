// Package operation is the Operator's runtime view: the Scenes of the
// Deployment the Project runs, with live Tag values, read-only. The operational
// picture (the Deployment, the Tag states, the Journal position and the
// connection) comes from a player.Player over the Project's Journal stream;
// rendering is left to livescene.View. The Draft and Library changes are
// invisible here until a Deploy makes a new Deployment, which reaches the
// Player as a Journal entry (ADR 0020).
package operation

import (
	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/livescene"
	"github.com/kipitix/growscada/internal/server/interface/ui/player"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
	"github.com/kipitix/growscada/internal/server/interface/ui/username"
)

const sceneStorageKey = "operation:sceneID"

type Operation struct {
	app.Compo
	// compoCtx is the component's own context, captured in OnMount; async
	// results are dispatched through it (see project.Project.compoCtx).
	compoCtx  app.Context
	mounted   bool
	ThemeMode string // exported so go-app detects theme changes and re-renders
	client    *apiclient.Client
	// projectID is the project shown, uuid.Nil if none; content is the client
	// of its content, nil if none (SetProject). The Scene and the WidgetTypes
	// come from the Deployment the project runs, never from the Draft.
	projectID uuid.UUID
	content   *apiclient.ProjectClient
	// player is the operational model of the project shown: the Deployment it
	// runs, its Tag states and the Journal position. It is replaced on a
	// switch of Project and closed when the mode leaves.
	player *player.Player
	// newSource builds the Player's entry source; nil means the live Journal
	// stream (a test sets its own).
	newSource func(*apiclient.ProjectClient) player.Source

	selectedSceneID uuid.UUID

	// shown and tabVisible gate the live stream (task 47): Presence exists
	// only while Operation is the shown mode and the tab is visible; hiding
	// either closes the stream and ends the session.
	shown      bool
	tabVisible bool
	// author is the name from Misc · User name; empty keeps presence off and
	// the screen points at the page.
	author string
	// ownSessionID is the presence session of the current stream; sessions
	// holds every live session of the Project for the overlays and badges.
	ownSessionID     string
	presenceSessions map[string]apiv0.PresenceSession
	presenceFailed   bool
	presenceQueue    []presenceReport
	presenceQueueGen uint64
	presenceSending  bool
	localHover       *presenceTarget
	localSelection   *presenceTarget
	openedSceneID    uuid.UUID
	openedDeployment int
	onVisibility     app.Func
}

func NewOperation(client *apiclient.Client) *Operation {
	return &Operation{
		client:           client,
		shown:            true,
		tabVisible:       true,
		presenceSessions: make(map[string]apiv0.PresenceSession),
	}
}

func (o *Operation) OnMount(ctx app.Context) {
	o.compoCtx, o.mounted = ctx, true
	o.author = username.Stored(ctx)
	o.tabVisible = tabVisible()
	ctx.ObserveState("theme", &o.ThemeMode)
	ctx.Handle(username.ActionChanged, func(ctx app.Context, a app.Action) {
		if name, ok := a.Value.(string); ok && name != o.author {
			o.author = name
			o.resetPresence(false)
			if o.mounted {
				o.stopPlayer()
				o.startPlayer()
			}
			o.compoCtx.Update()
		}
	})
	o.listenVisibility()
	o.selectedSceneID = uiutil.LoadID(ctx, o.sceneKey())
	o.startPlayer()
}

// OnDismount closes the Player's stream: the mode no longer shows anything
// until it is mounted again, which reads a fresh starting state.
func (o *Operation) OnDismount() {
	o.mounted = false
	o.stopPlayer()
	o.resetPresence(true)
	o.noVisibility()
}

// SetShown says whether Operation is the mode on screen. Root sets it before
// rendering; hiding the mode closes the live stream (and so ends the
// presence session), returning makes the Player resync and reopen it.
func (o *Operation) SetShown(shown bool) {
	if o.shown == shown {
		return
	}
	o.shown = shown
	if !shown {
		o.stopPlayer()
		o.resetPresence(true)
		return
	}
	if o.mounted {
		o.startPlayer()
	}
}

// SetProject shows the project id (uuid.Nil: none), dropping what was shown of
// another one and restoring the new one's selected Scene. A new Player reads
// the new Project's starting state at once; before the Operation is mounted
// it only remembers the project, whose Player that OnMount creates.
func (o *Operation) SetProject(id uuid.UUID) {
	if id == o.projectID {
		return
	}
	o.projectID, o.content = id, nil
	if id != uuid.Nil {
		o.content = o.client.Project(id)
	}
	if !o.mounted {
		return
	}
	o.selectedSceneID = uiutil.LoadID(o.compoCtx, o.sceneKey())
	o.startPlayer()
	// Root calls it, so nothing marks this component for an update.
	o.compoCtx.Update()
}

// startPlayer replaces the Player of the project shown with a fresh one. The
// Player reads the starting state and opens the stream itself.
func (o *Operation) startPlayer() {
	o.stopPlayer()
	if !o.mounted || o.content == nil || !o.shown || !o.tabVisible {
		return
	}
	o.resetPresence(false)
	var source player.Source
	if o.newSource != nil {
		source = o.newSource(o.content)
	} else {
		live := player.NewLiveSource(o.content)
		if o.author != "" {
			live.WithPresence(true)
		}
		source = live
	}
	o.player = player.New(o.compoCtx, o.content, source).
		WithOnChange(func() {
			o.compoCtx.Update()
			o.ensureOpenScene()
		}).
		WithPresence(o.onPresenceEvent)
	o.player.Resync()
}

func (o *Operation) stopPlayer() {
	if o.player != nil {
		o.player.Close()
		o.player = nil
	}
	o.resetPresence(false)
}

// sceneKey is the LocalStorage key of the selected Scene of the project
// shown.
func (o *Operation) sceneKey() string { return sceneStorageKey + ":" + o.projectID.String() }

func (o *Operation) selectScene(ctx app.Context, sceneID uuid.UUID) {
	if sceneID == o.selectedSceneID {
		return
	}
	o.selectedSceneID = sceneID
	uiutil.StoreID(ctx, o.sceneKey(), sceneID)
	o.onSceneChanged()
}

func (o *Operation) Render() app.UI {
	if o.content == nil {
		return uiutil.NoProject()
	}
	var view player.View
	if o.player != nil {
		view = o.player.View()
	}
	if !view.Deployed() {
		return app.Div().
			Style("display", "flex").
			Style("flex-direction", "column").
			Style("flex", "1").
			Style("min-width", "0").
			Style("min-height", "0").
			Body(o.renderUserNameHint(), renderNotDeployed())
	}
	selected := selectScene(view.Scenes, o.selectedSceneID)
	return app.Div().
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("flex", "1").
		Style("min-width", "0").
		Style("min-height", "0").
		Style("border", "1px solid var(--border)").
		Body(
			o.renderUserNameHint(),
			o.renderSceneTabs(view, selected),
			o.renderScene(view, selected),
		)
}

func (o *Operation) renderSceneTabs(view player.View, selected uuid.UUID) app.UI {
	tabs := make([]app.UI, 0, len(view.Scenes))
	for _, sc := range view.Scenes {
		sc := sc
		active := selected == sc.ID

		bg, borderBottom, color, fontWeight := "var(--bg-hover)", "2px solid transparent", "var(--text-2)", "normal"
		if active {
			bg, borderBottom, color, fontWeight = "var(--bg)", "2px solid var(--accent)", "var(--accent)", "600"
		}

		sceneAuthors := o.scenePresenceAuthors(sc.ID)
		sceneLabel := []app.UI{app.Span().Text(sc.Name)}
		if summary := uiutil.PresenceSummary(sceneAuthors); summary != "" {
			sceneLabel = append(sceneLabel, app.Span().
				Attr("data-scene-presence", sc.ID.String()).
				Style("margin-left", "6px").
				Style("padding", "0 5px").
				Style("border-radius", "8px").
				Style("font-size", "10px").
				Style("font-weight", "600").
				Style("color", "#fff").
				Style("background", "var(--accent)").
				Text(summary))
		}
		tabs = append(tabs, app.Div().
			Attr("role", "tab").
			Attr("aria-selected", active).
			Style("display", "inline-flex").
			Style("align-items", "center").
			Style("padding", "6px 14px").
			Style("font-size", "13px").
			Style("cursor", "pointer").
			Style("background", bg).
			Style("border-right", "1px solid var(--border)").
			Style("border-bottom", borderBottom).
			Style("color", color).
			Style("font-weight", fontWeight).
			Style("white-space", "nowrap").
			Body(sceneLabel...).
			// Scoped by the scene: go-app keeps a handler of the same func
			// literal on a reused tab, which would select the scene it showed
			// before the list changed.
			OnClick(func(ctx app.Context, e app.Event) {
				o.selectScene(ctx, sc.ID)
			}, app.EventScope(sc.ID.String())))
	}

	return app.Div().
		Attr("role", "tablist").
		Style("display", "flex").
		Style("flex-direction", "row").
		Style("flex-shrink", "0").
		Style("overflow-x", "auto").
		Style("border-bottom", "1px solid var(--border)").
		Style("background", "var(--bg-elevated)").
		Body(tabs...)
}

func (o *Operation) renderScene(view player.View, selected uuid.UUID) app.UI {
	sc, ok := uiutil.FindByID(view.Scenes, selected, uiutil.SceneID)
	if !ok {
		return app.Div().
			Style("flex", "1").
			Style("display", "flex").
			Style("align-items", "center").
			Style("justify-content", "center").
			Style("color", "var(--text-muted)").
			Style("font-size", "14px").
			Text("No scenes to show")
	}

	widgets := view.Widgets(sc.ID)
	overlays, sceneHover := o.overlaysFor(sc.ID)
	presenceEnabled := o.author != "" && !o.presenceFailed
	return &livescene.View{
		Scene:       sc,
		Widgets:     widgets,
		WidgetTypes: view.WidgetTypes,
		Tags: livescene.SceneTags(widgets, func(id uuid.UUID) (apiv0.TagResponse, bool) {
			tag, ok := view.Tags[id]
			return tag, ok
		}),
		Connected:       view.Connected,
		Theme:           o.ThemeMode,
		PresenceEnabled: presenceEnabled,
		OnPresence:      o.onScenePresence,
		Overlays:        overlays,
		SceneHover:      sceneHover,
	}
}

// renderNotDeployed is Operation's empty state: the Project runs no Deployment,
// so there is no configuration to show. The Draft is deliberately not shown in
// its place: it is not what the plant runs. The first Deploy arrives as a
// Journal entry and switches the screen without a reload.
func renderNotDeployed() app.UI {
	return app.Div().
		Attr("data-operation-not-deployed", "true").
		Style("flex", "1").
		Style("display", "flex").
		Style("flex-direction", "column").
		Style("align-items", "center").
		Style("justify-content", "center").
		Style("gap", "6px").
		Style("color", "var(--text-muted)").
		Body(
			app.Div().
				Style("font-size", "15px").
				Style("font-weight", "600").
				Text("Project is not deployed"),
			app.Div().
				Style("font-size", "13px").
				Text("Deploy its Draft from the Project mode to see its scenes here."),
		)
}

// renderUserNameHint asks for a name before Presence can start: without a
// user name the mode keeps showing live Tag values but opens the stream
// without presence (task 47). The link opens Misc · User name.
func (o *Operation) renderUserNameHint() app.UI {
	if o.author != "" {
		return app.Div()
	}
	return app.Div().
		Attr("data-operation-user-name-hint", "true").
		Style("display", "flex").
		Style("align-items", "center").
		Style("gap", "8px").
		Style("padding", "6px 10px").
		Style("border-bottom", "1px solid var(--border)").
		Style("background", "var(--bg-elevated)").
		Style("color", "var(--text-2)").
		Style("font-size", "12px").
		Body(
			app.Span().Text("Set your name to see who is hovering and selecting:"),
			uiutil.Button("Misc · User name", "", true, "Open the User name page", uiutil.ButtonBar,
				func(ctx app.Context, _ app.Event) { ctx.NewAction(username.ActionOpen) }),
		)
}
