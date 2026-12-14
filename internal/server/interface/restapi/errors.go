package restapi

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/application"
	"github.com/kipitix/growscada/internal/server/application/appdto"
	runtimeapp "github.com/kipitix/growscada/internal/server/application/runtime"
	"github.com/kipitix/growscada/internal/server/domain/device"
	"github.com/kipitix/growscada/internal/server/domain/devicetoken"
	"github.com/kipitix/growscada/internal/server/domain/draft"
	"github.com/kipitix/growscada/internal/server/domain/id"
	"github.com/kipitix/growscada/internal/server/domain/label"
	"github.com/kipitix/growscada/internal/server/domain/library"
	"github.com/kipitix/growscada/internal/server/domain/libraryimport"
	"github.com/kipitix/growscada/internal/server/domain/project"
	"github.com/kipitix/growscada/internal/server/domain/scene"
	"github.com/kipitix/growscada/internal/server/domain/settings"
	"github.com/kipitix/growscada/internal/server/domain/tag"
)

// resource is a REST resource as the client sees it: its name from the
// glossary and the path parameter that carries its ID in the router's
// patterns (wildcard), named like the API's fields since it appears in 400
// details.
type resource struct {
	name      string
	pathParam string
}

var (
	projectResource    = resource{name: "Project", pathParam: "project_id"}
	tagResource        = resource{name: "Tag", pathParam: "tag_id"}
	widgetTypeResource = resource{name: "WidgetType", pathParam: "widget_type_id"}
	sceneResource      = resource{name: "Scene", pathParam: "scene_id"}
	widgetResource     = resource{name: "Widget", pathParam: "widget_id"}
	libraryResource    = resource{name: "Library", pathParam: "library_id"}
	// A Library Import is named by its library within its project.
	libraryImportResource = resource{name: "LibraryImport", pathParam: "library_id"}
	deviceResource        = resource{name: "Device", pathParam: "device_id"}
	environmentResource   = resource{name: "Environment", pathParam: "environment_id"}
	// An Environment Device is named by its Device within its Environment.
	environmentDeviceResource = resource{name: "EnvironmentDevice", pathParam: "device_id"}
	// A Device Token is named by its Device: there is one per Device.
	deviceTokenResource = resource{name: "DeviceToken", pathParam: "device_id"}
	// A Deployment is named by its number within its Project.
	deploymentResource = resource{name: "Deployment", pathParam: "deployment_number"}
	// A saved state is named by its number within its Draft. The name is what a
	// person reads in a 404 and in a 409's title, so it says "Saved state", the
	// UI's word for it (task 84); the path and the DTOs name it too (task 88_2).
	savedStateResource = resource{name: "Saved state", pathParam: "saved_state_number"}
	// The per-user settings of the server are named by no path at all: the
	// person they belong to never is (task 81).
	userSettingsResource = resource{name: "UserSettings"}
	// A Label is named by its ID (task 85_2).
	labelResource = resource{name: "Label", pathParam: "label_id"}
	// Activity is the Runtime node's record of people's actions (task 47).
	activityResource = resource{name: "Activity"}
)

// wildcard is the router pattern segment that carries the resource's ID.
func (res resource) wildcard() string {
	return "{" + res.pathParam + "}"
}

// errorMapping maps a domain sentinel error to a response. A 404 names the
// resource and its ID from the path, or, for a resource the request names in
// its body (a batch write), from the error itself; 401, 403 and 409 carry a
// fixed detail, so the text of the wrapping errors never reaches the client. A
// row with another status is a 500 until sendError learns it.
type errorMapping struct {
	sentinel error
	status   int
	resource resource
	detail   string // for 409
}

// errorMappings is the only place the restapi knows the domain and the
// application sentinel errors.
var errorMappings = []errorMapping{
	{draft.ErrDraftConflict, http.StatusConflict, projectResource,
		"Draft was changed concurrently; reload it and retry"},
	{draft.ErrNothingToUndo, http.StatusConflict, projectResource,
		"Nothing to undo: the Draft has no change at the stack's position"},
	{draft.ErrNothingToRedo, http.StatusConflict, projectResource,
		"Nothing to redo: nothing was undone, or a new change replaced the redo tail"},
	{application.ErrNothingToDeploy, http.StatusConflict, savedStateResource,
		"Nothing to deploy: this saved state is the deployment the project runs"},
	{application.ErrNoDeploymentToDiscard, http.StatusConflict, projectResource,
		"Nothing to revert: the project runs no deployment"},
	{application.ErrNothingToDiscard, http.StatusConflict, projectResource,
		"Nothing to discard: the project has no saved state to fall back to"},
	{application.ErrNothingToOpen, http.StatusConflict, projectResource,
		"Nothing to open: the Draft of the project is the project file"},
	{application.ErrDraftNotDeployable, http.StatusConflict, projectResource,
		"The Draft cannot be exported: it is not deployable; repair the Draft first"},
	{application.ErrDeploymentNotDiscardable, http.StatusConflict, deploymentResource,
		"The Deployment names saved states of Libraries this server does not have; the Draft is left as it is"},
	{draft.ErrNothingToSave, http.StatusConflict, savedStateResource,
		"Nothing to save: the draft has not changed since the last save"},
	{application.ErrDraftNotSaveable, http.StatusConflict, savedStateResource,
		"The Draft cannot be saved: it cannot be assembled; repair the Draft first"},
	{draft.ErrSavedStateNotFound, http.StatusNotFound, savedStateResource, ""},
	{runtimeapp.ErrNothingToRollback, http.StatusConflict, deploymentResource,
		"Nothing to rollback: the deployment holds the document the project runs"},
	{runtimeapp.ErrPresenceSessionExpired, http.StatusConflict, activityResource,
		"Presence session has expired; reopen the live stream and resync"},
	{runtimeapp.ErrProjectNotDeployed, http.StatusConflict, projectResource,
		"Project runs no Deployment"},
	{runtimeapp.ErrStaleTarget, http.StatusConflict, activityResource,
		"Activity target is not in the Deployment in force; resync and retry"},
	{runtimeapp.ErrDeploymentNotFound, http.StatusNotFound, deploymentResource, ""},
	{project.ErrProjectNotFound, http.StatusNotFound, projectResource, ""},
	{project.ErrProjectConflict, http.StatusConflict, projectResource, "Project was changed concurrently; reload it and retry"},
	{project.ErrProjectNameTaken, http.StatusConflict, projectResource, "Project name is already taken"},
	{tag.ErrTagNotFound, http.StatusNotFound, tagResource, ""},
	{tag.ErrTagNameTaken, http.StatusConflict, tagResource, "Tag name is already taken in the project"},
	{tag.ErrSupplierOfAnotherProject, http.StatusBadRequest, tagResource, "The supplier is not a Device of the project"},
	{library.ErrLibraryNotFound, http.StatusNotFound, libraryResource, ""},
	{library.ErrLibraryConflict, http.StatusConflict, libraryResource, "Library was changed concurrently; reload it and retry"},
	{library.ErrLibraryNameTaken, http.StatusConflict, libraryResource, "Library name is already taken"},
	{library.ErrLibraryImported, http.StatusConflict, libraryResource, "Library is imported by Projects; remove the import first"},
	{application.ErrLibraryInRunningDeployment, http.StatusConflict, libraryResource,
		"Library is named by the running Deployment of a project; deploy a configuration without it first"},
	{library.ErrNothingToDiscard, http.StatusConflict, libraryResource, "Library has no saved state: there is nothing to discard"},
	{library.ErrWidgetTypeNotFound, http.StatusNotFound, widgetTypeResource, ""},
	{library.ErrWidgetTypeNameTaken, http.StatusConflict, widgetTypeResource, "WidgetType name is already taken in the library"},
	{libraryimport.ErrLibraryImportNotFound, http.StatusNotFound, libraryImportResource, ""},
	{libraryimport.ErrLibraryImportExists, http.StatusConflict, libraryImportResource, "Library is already imported in the project"},
	{libraryimport.ErrWidgetsOrphaned, http.StatusConflict, libraryImportResource,
		"Widgets of the project would be left without their WidgetType; remove them or change their type first"},
	{scene.ErrSceneNotFound, http.StatusNotFound, sceneResource, ""},
	{scene.ErrWidgetNotFound, http.StatusNotFound, widgetResource, ""},
	{scene.ErrNothingToMove, http.StatusConflict, sceneResource,
		"Nothing to move: the widgets already hold these positions"},
	{device.ErrDeviceNotFound, http.StatusNotFound, deviceResource, ""},
	{device.ErrDeviceNameTaken, http.StatusConflict, deviceResource, "Device name is already taken in the project"},
	{device.ErrDeviceInUse, http.StatusConflict, deviceResource,
		"Device is still in use: a Tag is supplied by it, or it stands in an environment"},
	{device.ErrEnvironmentNotFound, http.StatusNotFound, environmentResource, ""},
	{device.ErrEnvironmentNameTaken, http.StatusConflict, environmentResource, "Environment name is already taken in the project"},
	{device.ErrEnvironmentInUse, http.StatusConflict, environmentResource,
		"Environment still holds devices: remove their pairs first"},
	{device.ErrEnvironmentDeviceNotFound, http.StatusNotFound, environmentDeviceResource, ""},
	{device.ErrEnvironmentDeviceExists, http.StatusConflict, environmentDeviceResource, "Device is already in the environment"},
	{tag.ErrTagNotSuppliedByDevice, http.StatusForbidden, tagResource,
		"Tag is supplied by a Device: only that Device writes its value"},
	{devicetoken.ErrTokenNotFound, http.StatusNotFound, deviceTokenResource, ""},
	{devicetoken.ErrTokenExists, http.StatusConflict, deviceTokenResource,
		"Device already has a token; revoke or rotate it"},
	{settings.ErrSettingsConflict, http.StatusConflict, userSettingsResource,
		"Settings were changed concurrently; reload them and retry"},
	{label.ErrLabelNotFound, http.StatusNotFound, labelResource, ""},
	{label.ErrLabelNameTaken, http.StatusConflict, labelResource, "Label name is already taken"},
}

// sendError responds to an error from the application layer. Invalid input is
// a 400 naming the cause and goes first: a reference from the request body to
// something that does not exist is the caller's input, while a 404 answers a
// resource the request names — in the path, or in the body of a batch write
// (see notFoundInPath). Then the rows of errorMappings: 400 and 404 naming that
// resource, 401, 403 and 409 with a fixed detail, so the text of
// the wrapping errors never reaches the client. Anything else — and a 404
// that does not say which ID was not found, which is a service fault — is a
// 500 that logs the error and tells the client nothing internal.
func sendError(w http.ResponseWriter, r *http.Request, err error) {
	// A project file that does not validate answers every problem found, not
	// the first: the 400 carries them as file_issues (ADR 0018).
	var invalidFile application.ProjectFileError
	if errors.As(err, &invalidFile) {
		problem := NewBadRequest(err.Error(), r.URL.Path)
		problem.FileIssues = newFileIssues(invalidFile.Issues)
		sendProblem(w, problem)
		return
	}
	// A Draft the builder refuses names its reason in the 409's detail.
	var notDeployable application.DraftNotDeployableError
	if errors.As(err, &notDeployable) {
		sendProblem(w, NewConflict("Draft", notDeployable.Reason, r.URL.Path))
		return
	}
	// A Draft the builder refuses to save names its reason too.
	var notSaveable application.DraftNotSaveableError
	if errors.As(err, &notSaveable) {
		sendProblem(w, NewConflict(savedStateResource.name, notSaveable.Reason, r.URL.Path))
		return
	}
	// A Discard refused for foreign imports names the missing ones as file_issues.
	var notDiscardable application.DeploymentNotDiscardableError
	if errors.As(err, &notDiscardable) {
		problem := NewConflict(deploymentResource.name,
			"The Deployment names saved states of Libraries this server does not have; the Draft is left as it is", r.URL.Path)
		problem.FileIssues = newFileIssues(notDiscardable.Issues)
		sendProblem(w, problem)
		return
	}
	// A saved state named by the request body rather than the path: the 404
	// names the number the request stated (task 85_6).
	var missingSavedState application.MissingSavedStateError
	if errors.As(err, &missingSavedState) {
		sendProblem(w, NewNotFound(savedStateResource.name, strconv.Itoa(missingSavedState.Number), r.URL.Path))
		return
	}
	if errors.Is(err, runtimeapp.ErrInvalidPeriod) {
		sendProblem(w, NewBadRequest(err.Error(), r.URL.Path))
		return
	}
	if errors.Is(err, application.ErrInvalidInput) || errors.Is(err, runtimeapp.ErrInvalidInput) {
		var engineeringInvalid application.InvalidInputError
		if errors.As(err, &engineeringInvalid) {
			sendProblem(w, NewBadRequest(invalidInputDetail(engineeringInvalid), r.URL.Path))
			return
		}
		var runtimeInvalid runtimeapp.InvalidInputError
		if errors.As(err, &runtimeInvalid) {
			sendProblem(w, NewBadRequest(invalidInputDetail(runtimeInvalid), r.URL.Path))
			return
		}
		sendProblem(w, NewBadRequest(err.Error(), r.URL.Path))
		return
	}
	for _, m := range errorMappings {
		if !errors.Is(err, m.sentinel) {
			continue
		}
		switch m.status {
		case http.StatusBadRequest:
			sendProblem(w, NewBadRequest(m.detail, r.URL.Path))
		case http.StatusNotFound:
			pathID, ok := notFoundInPath(r, m, err)
			if !ok {
				sendInternalError(w, r, fmt.Errorf("%s not found, but not the one the path names by %s: %w",
					m.resource.name, m.resource.pathParam, err))
				return
			}
			sendProblem(w, NewNotFound(m.resource.name, pathID, r.URL.Path))
		case http.StatusUnauthorized:
			sendProblem(w, NewUnauthorized(m.detail, r.URL.Path))
		case http.StatusForbidden:
			sendProblem(w, NewForbidden(m.detail, r.URL.Path))
		case http.StatusConflict:
			detail := m.detail
			if errors.Is(err, application.ErrRaceLost) {
				// The request stated no version: nothing to reload, the server
				// has already retried.
				detail = m.resource.name + " kept changing while the request ran; retry it later"
			}
			problem := NewConflict(m.resource.name, detail, r.URL.Path)
			var conflict draft.ConflictError
			if errors.As(err, &conflict) {
				// The client states the Version it read; a newer one lets it
				// retry without rereading the Draft (ADR 0016). A Library's
				// Draft names the Library, a Project's the Project.
				if conflict.Scope.IsLibrary() {
					problem.Title = "Conflict: " + libraryResource.name
				}
				problem.Draft = &apiv0.DraftStateResponse{Version: conflict.Current}
			}
			var nothingToStep draft.NothingToStepError
			if errors.As(err, &nothingToStep) && nothingToStep.Scope.IsLibrary() {
				problem.Title = "Conflict: " + libraryResource.name
			}
			var orphans libraryimport.OrphansError
			if errors.As(err, &orphans) {
				for _, pw := range orphans.Widgets {
					problem.OrphanedWidgets = append(problem.OrphanedWidgets, newAffectedWidgetResponse(appdto.NewAffectedWidget(pw)))
				}
			}
			sendProblem(w, problem)
		case http.StatusInternalServerError:
			// A fault the client cannot fix, with an honest detail that says
			// what state the server is in; the wrapping error goes to the log.
			slog.Error("internal server error", "path", r.URL.Path, "method", r.Method, "error", err)
			sendProblem(w, NewInternalError(m.detail, r.URL.Path))
		default:
			sendInternalError(w, r, fmt.Errorf("error mapping for %d has no response: %w", m.status, err))
		}
		return
	}
	sendInternalError(w, r, err)
}

func invalidInputDetail(err interface{ Error() string }) string {
	switch e := err.(type) {
	case application.InvalidInputError:
		if e.Field != "" {
			return e.Field + ": " + e.Error()
		}
	case runtimeapp.InvalidInputError:
		if e.Field != "" {
			return e.Field + ": " + e.Error()
		}
	}
	return err.Error()
}

// notFoundInPath returns the ID of m's resource if err, a not-found of that
// resource, is about it. The ID comes from the path; a route that names its
// resource in the body instead of the path (a batch write) has no such path
// parameter, and the answer names the ID the error itself carries. An error
// that does not say which ID was not found (no id.NotFoundError) is taken to
// be about the path's.
func notFoundInPath(r *http.Request, m errorMapping, err error) (string, bool) {
	var nf id.NotFoundError
	namesID := errors.As(err, &nf) && nf.Err == m.sentinel
	pathID := r.PathValue(m.resource.pathParam)
	if pathID == "" {
		if namesID {
			return nf.ID.String(), true
		}
		return "", false
	}
	if namesID {
		parsed, perr := uuid.Parse(pathID)
		if perr != nil || parsed != nf.ID {
			return "", false
		}
	}
	return pathID, true
}

// isNotFound reports whether err says that res does not exist, for a handler
// whose answer to that is not an error (a lookup by name finding nothing).
func isNotFound(err error, res resource) bool {
	for _, m := range errorMappings {
		if m.status == http.StatusNotFound && m.resource == res && errors.Is(err, m.sentinel) {
			return true
		}
	}
	return false
}

// pathUUID parses the ID of res from the request path. On failure it has
// already sent a 400 and returns false.
// pathUUID parses the ID of res from the request path. On failure it has
// already sent a 400 and returns false.
func pathUUID(w http.ResponseWriter, r *http.Request, res resource) (uuid.UUID, bool) {
	raw := r.PathValue(res.pathParam)
	id, err := uuid.Parse(raw)
	if err != nil {
		sendProblem(w, NewBadRequest(fmt.Sprintf("%s: '%s' is not a valid UUID", res.pathParam, raw), r.URL.Path))
		return uuid.Nil, false
	}
	return id, true
}

// pathInt parses the number of res from the request path. On failure it has
// already sent a 400 and returns false.
func pathInt(w http.ResponseWriter, r *http.Request, res resource) (int, bool) {
	raw := r.PathValue(res.pathParam)
	n, err := strconv.Atoi(raw)
	if err != nil {
		sendProblem(w, NewBadRequest(res.pathParam+": '"+raw+"' is not a number", r.URL.Path))
		return 0, false
	}
	return n, true
}

// sendInternalError logs the full error and sends a generic 500 to the client.
func sendInternalError(w http.ResponseWriter, r *http.Request, err error) {
	slog.Error("internal server error", "path", r.URL.Path, "method", r.Method, "error", err)
	sendProblem(w, NewInternalError("an internal error occurred", r.URL.Path))
}
