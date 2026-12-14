package restapi

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/kipitix/growscada/contract"
	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/application"
	runtimeapp "github.com/kipitix/growscada/internal/server/application/runtime"
	"github.com/kipitix/growscada/internal/server/interface/eventbus"
)

type APIRouter struct {
	serveMux               *http.ServeMux
	projectsHandlers       *ProjectsHandlers
	librariesHandlers      *LibrariesHandlers
	libraryImportsHandlers *LibraryImportsHandlers
	tagsHandlers           *TagsHandlers
	widgetTypesHandlers    *WidgetTypesHandlers
	widgetsHandlers        *WidgetsHandlers
	scenesHandlers         *ScenesHandlers
	devicesHandlers        *DevicesHandlers
	environmentsHandlers   *EnvironmentsHandlers
	deviceTokensHandlers   *DeviceTokensHandlers
	deviceConfigHandlers   *DeviceConfigHandlers
	deviceWhoAmIHandlers   *DeviceIdentityHandlers
	deployHandlers         *DeployHandlers
	draftHandlers          *DraftHandlers
	draftChangesHandlers   *DraftChangesHandlers
	deploymentsHandlers    *DeploymentHandlers
	projectFileHandlers    *ProjectFileHandlers
	savedStateHandlers     *SavedStateHandlers
	settingsHandlers       *SettingsHandlers
	labelHandlers          *LabelHandlers
	eventsHandlers         *EventsHandlers
	journalHandlers        *JournalHandlers
	activityHandlers       *ActivityHandlers
	operationHandlers      *OperationHandlers
}

func (r APIRouter) ServeMux() http.Handler {
	return schemaVersionMiddleware(corsMiddleware(r.serveMux))
}

// Close prepares the router for graceful shutdown: the SSE event hub leaves
// the EventBus and ends every open event stream, and later streams get 503.
// http.Server.Shutdown waits for those streams, so Close must not wait for
// Shutdown to return.
func (r APIRouter) Close() {
	r.eventsHandlers.Close()
	r.journalHandlers.Close()
}

// corsMaxAge is how long, in seconds, a browser may cache a CORS preflight.
const corsMaxAge = "7200"

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, "+contract.SchemaVersionHeader)
		w.Header().Set("Access-Control-Expose-Headers", contract.SchemaVersionHeader+", Content-Disposition")
		// Lets the browser reuse a preflight instead of repeating it before every
		// POST/PUT/PATCH/DELETE; browsers cap the value (Chromium at 2 hours).
		w.Header().Set("Access-Control-Max-Age", corsMaxAge)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Services are the services the server API serves: the Engineering node's,
// and the Runtime node's TagStates, which writes the tags' states,
// DeviceTokens, which authenticates Devices and manages their tokens,
// Deployments, which reads the running Deployment, DeviceConfig, which reads
// the running Deployment's copies, and Operation, which reads the starting
// state of Operation (ADR 0011, ADR 0020). A Device token service that is nil
// is a server without the Runtime node: token management answers 404.
type Services struct {
	Projects       application.ProjectService
	Tags           application.TagService
	TagStates      runtimeapp.TagStateService
	Libraries      application.LibraryService
	WidgetTypes    application.WidgetTypeService
	LibraryImports application.LibraryImportService
	Scenes         application.SceneService
	Devices        application.DeviceService
	Environments   application.EnvironmentService
	Draft          application.DraftService
	DraftChanges   application.DraftChangesService
	Discard        application.DiscardService
	ProjectFiles   application.ProjectFileService
	SavedStates    application.SavedStateService
	// Settings are the per-user settings of the server (task 81): one
	// person's view of its content, never its content (ADR 0024).
	Settings application.SettingsService
	// Labels are the named marks on saved states of the Organization
	// (task 85_2; ADR 0025): metadata, never content.
	Labels       application.LabelService
	Deploy       application.DeployService
	Deployments  runtimeapp.DeploymentService
	DeviceConfig runtimeapp.DeviceConfigService
	DeviceTokens runtimeapp.DeviceTokenService
	Journal      runtimeapp.JournalService
	Activity     runtimeapp.ActivityService
	Operation    runtimeapp.OperationStateService
}

// NewRouter returns the server API over the services of both roles.
func NewRouter(services Services, eventBus eventbus.EventBus, maxSSEClients int) *APIRouter {
	projectService, tagService, tagStateService := services.Projects, services.Tags, services.TagStates
	widgetTypeService, sceneService := services.WidgetTypes, services.Scenes
	router := &APIRouter{
		serveMux:               http.NewServeMux(),
		projectsHandlers:       NewProjectsHandler(projectService),
		librariesHandlers:      NewLibrariesHandler(services.Libraries),
		libraryImportsHandlers: NewLibraryImportsHandler(services.LibraryImports),
		tagsHandlers:           NewTagsHandler(tagService, tagStateService, services.DeviceTokens),
		widgetTypesHandlers:    NewWidgetTypesHandler(widgetTypeService),
		widgetsHandlers:        NewWidgetsHandler(sceneService),
		scenesHandlers:         NewScenesHandler(sceneService),
		devicesHandlers:        NewDevicesHandler(services.Devices),
		environmentsHandlers:   NewEnvironmentsHandler(services.Environments),
		deviceTokensHandlers:   NewDeviceTokensHandler(services.DeviceTokens, services.Devices),
		deviceConfigHandlers:   NewDeviceConfigHandler(services.DeviceConfig, services.DeviceTokens),
		deviceWhoAmIHandlers:   NewDeviceIdentityHandler(services.DeviceTokens),
		deployHandlers:         NewDeployHandler(services.Discard, services.Deploy, services.Deployments, services.TagStates),
		draftHandlers:          NewDraftHandler(services.Draft),
		draftChangesHandlers:   NewDraftChangesHandler(services.DraftChanges),
		deploymentsHandlers:    NewDeploymentHandler(services.Deployments),
		projectFileHandlers:    NewProjectFileHandler(services.ProjectFiles),
		savedStateHandlers:     NewSavedStateHandler(services.SavedStates, services.Labels),
		settingsHandlers:       NewSettingsHandler(services.Settings),
		labelHandlers:          NewLabelHandler(services.Labels),
		eventsHandlers:         NewEventsHandler(eventBus, projectService, maxSSEClients, WithDeviceTokens(services.DeviceTokens)),
		journalHandlers:        NewJournalHandler(services.Journal, services.Activity, eventBus),
		activityHandlers:       NewActivityHandler(services.Activity),
		operationHandlers:      NewOperationHandler(services.Operation),
	}
	for _, rt := range router.routes() {
		router.serveMux.HandleFunc(rt.pattern, rt.handler)
	}
	return router
}

// route is one ServeMux pattern and its handler.
type route struct {
	pattern string
	handler http.HandlerFunc
}

// routes is every route of the API. The Bruno collection check
// (bruno_collection_internal_test.go) matches the collection against it.
// The content of a project lives under its path, pp (ADR 0006).
func (r *APIRouter) routes() []route {
	const p = apiv0.PathPrefix
	pp := p + apiv0.ProjectPath(projectResource.wildcard())
	lp := p + apiv0.LibraryPath(libraryResource.wildcard())
	projects, tags, widgetTypes, widgets, scenes := r.projectsHandlers, r.tagsHandlers, r.widgetTypesHandlers, r.widgetsHandlers, r.scenesHandlers
	libraries, imports := r.librariesHandlers, r.libraryImportsHandlers
	devices, environments := r.devicesHandlers, r.environmentsHandlers
	tokens, config := r.deviceTokensHandlers, r.deviceConfigHandlers
	deploy := r.deployHandlers
	deployments := r.deploymentsHandlers
	changes := r.draftChangesHandlers
	savedStates := r.savedStateHandlers
	settings := r.settingsHandlers
	labels := r.labelHandlers
	return []route{
		{"GET " + p + "/projects", projects.GetProjects},
		{"GET " + pp, projects.GetProjectsByID},
		{"POST " + p + "/projects", projects.PostProjects},
		{"PUT " + pp, projects.PutProjectsByID},
		{"DELETE " + pp, projects.DeleteProjectsByID},

		// The per-user settings of the server (task 81, task 83, ADR 0024):
		// one person's view of the libraries and of the projects, stored apart
		// from them.
		{"GET " + p + apiv0.LibraryOrderPath, settings.GetLibraryOrder},
		{"PUT " + p + apiv0.LibraryOrderPath, settings.PutLibraryOrder},
		{"GET " + p + apiv0.ProjectOrderPath, settings.GetProjectOrder},
		{"PUT " + p + apiv0.ProjectOrderPath, settings.PutProjectOrder},
		// The order of one library's WidgetTypes (task 99) and of one project's
		// Scenes (task 101): the same kind of setting, its key naming the
		// library or the project, so each of them has its own.
		{"GET " + p + apiv0.WidgetTypeOrderPath(libraryResource.wildcard()), settings.GetWidgetTypeOrder},
		{"PUT " + p + apiv0.WidgetTypeOrderPath(libraryResource.wildcard()), settings.PutWidgetTypeOrder},
		{"GET " + p + apiv0.SceneOrderPath(projectResource.wildcard()), settings.GetSceneOrder},
		{"PUT " + p + apiv0.SceneOrderPath(projectResource.wildcard()), settings.PutSceneOrder},
		// The order of one project's Tags (task 102), the same kind of setting,
		// its key naming the project.
		{"GET " + p + apiv0.TagOrderPath(projectResource.wildcard()), settings.GetTagOrder},
		{"PUT " + p + apiv0.TagOrderPath(projectResource.wildcard()), settings.PutTagOrder},

		// The labels of the Organization (task 85_2; ADR 0025): metadata on
		// saved states, never content of a Draft.
		{"GET " + p + apiv0.LabelPath, labels.GetLabels},
		{"POST " + p + apiv0.LabelPath, labels.PostLabels},
		{"PATCH " + p + apiv0.LabelPath + "/" + labelResource.wildcard(), labels.PatchLabelsByID},
		{"DELETE " + p + apiv0.LabelPath + "/" + labelResource.wildcard(), labels.DeleteLabelsByID},

		{"GET " + pp + "/tags", tags.GetTags},
		{"GET " + pp + "/tags/" + tagResource.wildcard(), tags.GetTagsByID},
		{"POST " + pp + "/tags", tags.PostTags},
		{"PUT " + pp + "/tags/" + tagResource.wildcard(), tags.PutTagsByID},
		{"DELETE " + pp + "/tags/" + tagResource.wildcard(), tags.DeleteTagsByID},
		{"PATCH " + pp + "/tags/" + tagResource.wildcard() + "/value", tags.PatchTagsValue},

		{"GET " + p + "/libraries", libraries.GetLibraries},
		{"GET " + lp, libraries.GetLibrariesByID},
		{"POST " + p + "/libraries", libraries.PostLibraries},
		{"PUT " + lp, libraries.PutLibrariesByID},
		{"DELETE " + lp, libraries.DeleteLibrariesByID},
		{"GET " + lp + "/draft", libraries.GetDraft},
		{"POST " + lp + "/discard", libraries.PostDiscard},
		{"GET " + lp + apiv0.DraftChangesPath, changes.GetLibraryDraftChanges},
		{"POST " + lp + apiv0.DraftChangesUndoPath, changes.PostLibraryDraftChangesUndo},
		{"POST " + lp + apiv0.DraftChangesRedoPath, changes.PostLibraryDraftChangesRedo},
		{"GET " + lp + apiv0.SavedStatePath, savedStates.GetSavedStates},
		{"POST " + lp + apiv0.SavedStatePath, savedStates.PostSavedState},
		{"GET " + lp + apiv0.SavedStatePath + "/" + savedStateResource.wildcard(), savedStates.GetSavedStateByNumber},
		{"PATCH " + lp + apiv0.SavedStatePath + "/" + savedStateResource.wildcard(), savedStates.PatchSavedState},
		{"POST " + lp + apiv0.SavedStatePath + "/" + savedStateResource.wildcard() + apiv0.SavedStateLoadPath, libraries.PostSavedStateLoad},
		{"PUT " + lp + apiv0.SavedStatePath + "/" + savedStateResource.wildcard() + apiv0.SavedStateLabelsPath + "/" + labelResource.wildcard(), savedStates.PutSavedStateLabel},
		{"DELETE " + lp + apiv0.SavedStatePath + "/" + savedStateResource.wildcard() + apiv0.SavedStateLabelsPath + "/" + labelResource.wildcard(), savedStates.DeleteSavedStateLabel},
		// The Commit routes of before task 88_2 answer 410, naming the saved
		// state routes (removed with API 1.0; ADR 0026).
		{"GET " + lp + removedSavedStatesPath, savedStatesRenamed},
		{"POST " + lp + removedSavedStatesPath, savedStatesRenamed},
		{"GET " + lp + removedSavedStatesPath + "/" + savedStateResource.wildcard(), savedStatesRenamed},
		{"PATCH " + lp + removedSavedStatesPath + "/" + savedStateResource.wildcard(), savedStatesRenamed},
		{"POST " + lp + removedSavedStatesPath + "/" + savedStateResource.wildcard() + apiv0.SavedStateLoadPath, savedStatesRenamed},
		{"PUT " + lp + removedSavedStatesPath + "/" + savedStateResource.wildcard() + apiv0.SavedStateLabelsPath + "/" + labelResource.wildcard(), savedStatesRenamed},
		{"DELETE " + lp + removedSavedStatesPath + "/" + savedStateResource.wildcard() + apiv0.SavedStateLabelsPath + "/" + labelResource.wildcard(), savedStatesRenamed},

		{"GET " + lp + "/widget-types", widgetTypes.GetWidgetTypes},
		{"GET " + lp + "/widget-types/" + widgetTypeResource.wildcard(), widgetTypes.GetWidgetTypesByID},
		{"POST " + lp + "/widget-types", widgetTypes.PostWidgetTypes},
		{"PUT " + lp + "/widget-types/" + widgetTypeResource.wildcard(), widgetTypes.PutWidgetTypesByID},
		{"DELETE " + lp + "/widget-types/" + widgetTypeResource.wildcard(), widgetTypes.DeleteWidgetTypesByID},

		{"GET " + lp + removedDraftLockPath, draftLockRemoved},
		{"POST " + lp + removedDraftLockPath, draftLockRemoved},
		{"DELETE " + lp + removedDraftLockPath, draftLockRemoved},
		{"POST " + lp + removedDraftLockPath + "/takeover", draftLockRemoved},

		{"GET " + pp + "/library-imports", imports.GetLibraryImports},
		{"PUT " + pp + "/library-imports/" + libraryImportResource.wildcard(), imports.PutLibraryImport},
		{"DELETE " + pp + "/library-imports/" + libraryImportResource.wildcard(), imports.DeleteLibraryImport},
		{"GET " + pp + "/library-imports/" + libraryImportResource.wildcard() + "/impact", imports.GetLibraryImportImpact},
		{"GET " + pp + "/library-imports/widget-types", imports.GetImportedWidgetTypes},

		{"GET " + pp + "/scenes/" + sceneResource.wildcard() + "/widgets", widgets.GetWidgetsBySceneID},
		{"POST " + pp + "/scenes/" + sceneResource.wildcard() + "/widgets", widgets.PostWidgets},
		{"PATCH " + pp + "/scenes/" + sceneResource.wildcard() + "/widgets", widgets.PatchWidgets},
		{"GET " + pp + "/scenes/" + sceneResource.wildcard() + "/widgets/" + widgetResource.wildcard(), widgets.GetWidgetsByID},
		{"PUT " + pp + "/scenes/" + sceneResource.wildcard() + "/widgets/" + widgetResource.wildcard(), widgets.PutWidgetsByID},
		{"DELETE " + pp + "/scenes/" + sceneResource.wildcard() + "/widgets/" + widgetResource.wildcard(), widgets.DeleteWidgetsByID},

		{"GET " + pp + "/scenes", scenes.GetScenes},
		{"GET " + pp + "/scenes/" + sceneResource.wildcard(), scenes.GetScenesByID},
		{"POST " + pp + "/scenes", scenes.PostScenes},
		{"PUT " + pp + "/scenes/" + sceneResource.wildcard(), scenes.PutScenesByID},
		{"DELETE " + pp + "/scenes/" + sceneResource.wildcard(), scenes.DeleteScenesByID},

		{"GET " + pp + "/devices", devices.GetDevices},
		{"GET " + pp + "/devices/" + deviceResource.wildcard(), devices.GetDevicesByID},
		{"POST " + pp + "/devices", devices.PostDevices},
		{"PUT " + pp + "/devices/" + deviceResource.wildcard(), devices.PutDevicesByID},
		{"DELETE " + pp + "/devices/" + deviceResource.wildcard(), devices.DeleteDevicesByID},
		{"GET " + pp + "/devices/" + deviceResource.wildcard() + "/token", tokens.GetDeviceToken},
		{"POST " + pp + "/devices/" + deviceResource.wildcard() + "/token", tokens.PostDeviceToken},
		{"DELETE " + pp + "/devices/" + deviceResource.wildcard() + "/token", tokens.DeleteDeviceToken},
		{"POST " + pp + "/devices/" + deviceResource.wildcard() + "/token/rotate", tokens.PostDeviceTokenRotate},
		// The tokens of a Project, orphaned ones included (task 66): a read of
		// the Runtime node, which states no Version and publishes no event.
		{"GET " + pp + "/device-tokens", tokens.GetDeviceTokens},

		{"GET " + pp + "/environments", environments.GetEnvironments}, {"GET " + pp + "/environments/" + environmentResource.wildcard(), environments.GetEnvironmentsByID},
		{"POST " + pp + "/environments", environments.PostEnvironments},
		{"PUT " + pp + "/environments/" + environmentResource.wildcard(), environments.PutEnvironmentsByID},
		{"DELETE " + pp + "/environments/" + environmentResource.wildcard(), environments.DeleteEnvironmentsByID},
		{"GET " + pp + "/environments/" + environmentResource.wildcard() + "/devices", environments.GetEnvironmentDevices},
		{"PUT " + pp + "/environments/" + environmentResource.wildcard() + "/devices/" + deviceResource.wildcard(), environments.PutEnvironmentDevice},
		{"DELETE " + pp + "/environments/" + environmentResource.wildcard() + "/devices/" + deviceResource.wildcard(), environments.DeleteEnvironmentDevice},

		{"GET " + pp + apiv0.DraftPath, r.draftHandlers.GetDraft},
		{"GET " + pp + apiv0.DraftChangesPath, changes.GetProjectDraftChanges},
		{"POST " + pp + apiv0.DraftChangesUndoPath, changes.PostProjectDraftChangesUndo},
		{"POST " + pp + apiv0.DraftChangesRedoPath, changes.PostProjectDraftChangesRedo},
		{"GET " + pp + apiv0.SavedStatePath, savedStates.GetSavedStates},
		{"POST " + pp + apiv0.SavedStatePath, savedStates.PostSavedState},
		{"GET " + pp + apiv0.SavedStatePath + "/" + savedStateResource.wildcard(), savedStates.GetSavedStateByNumber},
		{"PATCH " + pp + apiv0.SavedStatePath + "/" + savedStateResource.wildcard(), savedStates.PatchSavedState},
		{"POST " + pp + apiv0.SavedStatePath + "/" + savedStateResource.wildcard() + apiv0.SavedStateLoadPath, deploy.PostSavedStateLoad},
		{"POST " + pp + apiv0.SavedStatePath + "/" + savedStateResource.wildcard() + apiv0.SavedStateDeployPath, deploy.PostSavedStateDeploy},
		{"GET " + pp + apiv0.SavedStatePath + "/" + savedStateResource.wildcard() + "/projectfile", savedStates.GetSavedStateProjectFile},
		{"PUT " + pp + apiv0.SavedStatePath + "/" + savedStateResource.wildcard() + apiv0.SavedStateLabelsPath + "/" + labelResource.wildcard(), savedStates.PutSavedStateLabel},
		{"DELETE " + pp + apiv0.SavedStatePath + "/" + savedStateResource.wildcard() + apiv0.SavedStateLabelsPath + "/" + labelResource.wildcard(), savedStates.DeleteSavedStateLabel},
		// The Commit routes of before task 88_2 answer 410, naming the saved
		// state routes (removed with API 1.0; ADR 0026).
		{"GET " + pp + removedSavedStatesPath, savedStatesRenamed},
		{"POST " + pp + removedSavedStatesPath, savedStatesRenamed},
		{"GET " + pp + removedSavedStatesPath + "/" + savedStateResource.wildcard(), savedStatesRenamed},
		{"PATCH " + pp + removedSavedStatesPath + "/" + savedStateResource.wildcard(), savedStatesRenamed},
		{"POST " + pp + removedSavedStatesPath + "/" + savedStateResource.wildcard() + apiv0.SavedStateLoadPath, savedStatesRenamed},
		{"POST " + pp + removedSavedStatesPath + "/" + savedStateResource.wildcard() + apiv0.SavedStateDeployPath, savedStatesRenamed},
		{"GET " + pp + removedSavedStatesPath + "/" + savedStateResource.wildcard() + "/projectfile", savedStatesRenamed},
		{"PUT " + pp + removedSavedStatesPath + "/" + savedStateResource.wildcard() + apiv0.SavedStateLabelsPath + "/" + labelResource.wildcard(), savedStatesRenamed},
		{"DELETE " + pp + removedSavedStatesPath + "/" + savedStateResource.wildcard() + apiv0.SavedStateLabelsPath + "/" + labelResource.wildcard(), savedStatesRenamed},
		{"GET " + pp + "/deployment", deploy.GetDeployment},
		{"GET " + pp + "/deployments", deployments.GetDeployments},
		{"GET " + pp + "/deployments/" + deploymentResource.wildcard(), deployments.GetDeploymentByNumber},
		{"POST " + pp + "/deployments/" + deploymentResource.wildcard() + "/rollback", deployments.PostRollback},
		// The Revision routes of before task 72_9 answer 410, naming the
		// Deployment routes (removed with API 1.0).
		{"GET " + pp + removedDeploymentPath, deploymentRenamed},
		{"GET " + pp + removedDeploymentsPath, deploymentRenamed},
		{"GET " + pp + removedDeploymentsPath + "/" + deploymentResource.wildcard(), deploymentRenamed},
		{"GET " + pp + removedDeploymentsPath + "/" + deploymentResource.wildcard() + "/projectfile", deploymentRenamed},
		{"POST " + pp + removedDeploymentsPath + "/" + deploymentResource.wildcard() + "/rollback", deploymentRenamed},
		{"GET " + pp + "/projectfile", r.projectFileHandlers.GetDraftProjectFile},
		{"POST " + pp + "/projectfile", r.projectFileHandlers.PostProjectFile},
		{"POST " + pp + "/projectfile/deploy", r.projectFileHandlers.PostProjectFileDeploy},
		{"GET " + pp + "/deployments/" + deploymentResource.wildcard() + "/projectfile", r.projectFileHandlers.GetDeploymentProjectFile},
		{"GET " + pp + "/tag-states", deploy.GetTagStates},
		{"GET " + pp + apiv0.JournalPath, r.journalHandlers.GetJournal},
		{"GET " + pp + apiv0.JournalEventsPath, r.journalHandlers.GetJournalEvents},
		{"GET " + pp + apiv0.ActivityPath, r.activityHandlers.GetActivity},
		{"POST " + pp + apiv0.ActivityPath, r.activityHandlers.PostActivity},
		{"GET " + pp + apiv0.OperationPath, r.operationHandlers.GetOperation},
		// A Deploy of the Draft took the Draft before task 72_4; it answers
		// 410 and names the Deploy-of-a-saved-state route (removed with API
		// 1.0).
		{"POST " + pp + "/deploy", deployDraftRemoved},
		{"POST " + pp + "/discard", deploy.PostDiscard},
		{"POST " + pp + apiv0.RevertToDeployedPath, deploy.PostRevert},

		{"GET " + pp + removedDraftLockPath, draftLockRemoved},
		{"POST " + pp + removedDraftLockPath, draftLockRemoved},
		{"DELETE " + pp + removedDraftLockPath, draftLockRemoved},
		{"POST " + pp + removedDraftLockPath + "/takeover", draftLockRemoved},

		{"GET " + p + "/device", r.deviceWhoAmIHandlers.GetDeviceIdentity},
		{"GET " + p + "/device/config", config.GetDeviceConfig},
		{"GET " + p + "/device/events", r.eventsHandlers.GetDeviceEvents},

		{"GET " + p + "/events", r.eventsHandlers.GetEvents},
		{"GET " + pp + "/events", r.eventsHandlers.GetProjectEvents},

		// The Tags and the Scenes of a Project lived under these top-level
		// prefixes before task 31: they are content of a Project now, and the
		// old prefixes answer 410 for every method (OPTIONS is the CORS
		// preflight's) and every path under them (removed with API 1.0;
		// ADR 0006).
		{p + removedContentTagPath, contentMoved},
		{p + removedContentTagPath + "/", contentMoved},
		{p + removedContentScenePath, contentMoved},
		{p + removedContentScenePath + "/", contentMoved},

		{preVersioningPathPrefix + "/", preVersioningGone},
	}
}

// preVersioningPathPrefix is where the API lived before ADR 0005: the shapes
// of today's v0. A client still calling it is told where the API moved rather
// than getting a bare 404. Remove it when the API reaches 1.0, where the path
// takes its real meaning.
const preVersioningPathPrefix = "/api/v1"

func preVersioningGone(w http.ResponseWriter, r *http.Request) {
	detail := fmt.Sprintf("%s is the server API from before contract versioning: use %s",
		preVersioningPathPrefix, apiv0.PathPrefix)
	sendProblem(w, NewGone(detail, r.URL.Path))
}

// sendJSONResponse writes a successful JSON response with the given status
// code. Errors go through sendProblem.
func sendJSONResponse(w http.ResponseWriter, status int, data any) {
	writeJSON(w, status, "application/json", data)
}

// sendProblem writes Problem Details as application/problem+json (RFC 7807),
// with the status the problem states.
func sendProblem(w http.ResponseWriter, p *apiv0.Problem) {
	if p.Status == http.StatusUnauthorized {
		// RFC 9110: a 401 carries at least one challenge.
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	writeJSON(w, p.Status, "application/problem+json", p)
}

func writeJSON(w http.ResponseWriter, status int, contentType string, data any) {
	body, err := json.Marshal(data)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	w.Write(body) //nolint:errcheck
}
