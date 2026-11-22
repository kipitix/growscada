package restapi

import (
	"net/http"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/application"
)

// SettingsHandlers serves the per-user settings of the server (task 81,
// ADR 0024): the way the person the server acts for sees its content. The
// owner is never named by the path — the service knows it, and with
// authentication it comes from the request's principal (task 50).
type SettingsHandlers struct {
	service application.SettingsService
}

func NewSettingsHandler(s application.SettingsService) *SettingsHandlers {
	return &SettingsHandlers{service: s}
}

// GetLibraryOrder handles GET /settings/library-order: the order the person
// stated, and the Version their next write states. A person who never
// reordered is 200 with Version 0 and no library, never a 404.
func (h SettingsHandlers) GetLibraryOrder(w http.ResponseWriter, r *http.Request) {
	order, err := h.service.LibraryOrder(r.Context())
	if err != nil {
		sendError(w, r, err)
		return
	}
	sendJSONResponse(w, http.StatusOK, newLibraryOrderResponse(order))
}

// PutLibraryOrder handles PUT /settings/library-order: the whole order the
// client shows, stored at the Version the request states. A stale Version is
// 409; repetitions are dropped and the IDs of missing libraries are tolerated
// (ADR 0024).
func (h SettingsHandlers) PutLibraryOrder(w http.ResponseWriter, r *http.Request) {
	var request apiv0.SetLibraryOrderRequest
	if !decodeRequest(w, r, &request) {
		return
	}
	// library_ids is required, as the schema states: an absent one and an empty
	// one decode alike, so the absent one is refused here — a client that
	// forgets the field must not wipe the order. [] is a person who placed no
	// library.
	if request.LibraryIDs == nil {
		sendProblem(w, NewBadRequest("library_ids is required: send the whole order, [] for none", r.URL.Path))
		return
	}
	order, err := h.service.SetLibraryOrder(r.Context(), request.Version, request.LibraryIDs)
	if err != nil {
		sendError(w, r, err)
		return
	}
	sendJSONResponse(w, http.StatusOK, newLibraryOrderResponse(order))
}

// GetProjectOrder handles GET /settings/project-order: the project order the
// person stated, and the Version their next write states (task 83). A person
// who never reordered is 200 with Version 0 and no project, never a 404.
func (h SettingsHandlers) GetProjectOrder(w http.ResponseWriter, r *http.Request) {
	order, err := h.service.ProjectOrder(r.Context())
	if err != nil {
		sendError(w, r, err)
		return
	}
	sendJSONResponse(w, http.StatusOK, newProjectOrderResponse(order))
}

// PutProjectOrder handles PUT /settings/project-order: the whole order the
// client shows, stored at the Version the request states (task 83). A stale
// Version is 409; repetitions are dropped and the IDs of missing projects are
// tolerated (ADR 0024).
func (h SettingsHandlers) PutProjectOrder(w http.ResponseWriter, r *http.Request) {
	var request apiv0.SetProjectOrderRequest
	if !decodeRequest(w, r, &request) {
		return
	}
	// project_ids is required, as library_ids is: a client that forgets the
	// field must not wipe the order. [] is a person who placed no project.
	if request.ProjectIDs == nil {
		sendProblem(w, NewBadRequest("project_ids is required: send the whole order, [] for none", r.URL.Path))
		return
	}
	order, err := h.service.SetProjectOrder(r.Context(), request.Version, request.ProjectIDs)
	if err != nil {
		sendError(w, r, err)
		return
	}
	sendJSONResponse(w, http.StatusOK, newProjectOrderResponse(order))
}

// GetWidgetTypeOrder handles
// GET /settings/libraries/{library_id}/widget-type-order: the order of one
// library's WidgetTypes the person stated, and the Version their next write
// states (task 99). A person who never arranged this library is 200 with
// Version 0 and no type, never a 404.
func (h SettingsHandlers) GetWidgetTypeOrder(w http.ResponseWriter, r *http.Request) {
	libraryID, ok := pathUUID(w, r, libraryResource)
	if !ok {
		return
	}
	order, err := h.service.WidgetTypeOrder(r.Context(), libraryID)
	if err != nil {
		sendError(w, r, err)
		return
	}
	sendJSONResponse(w, http.StatusOK, newWidgetTypeOrderResponse(order))
}

// PutWidgetTypeOrder handles
// PUT /settings/libraries/{library_id}/widget-type-order: the whole order of
// that library's WidgetTypes the client shows, stored at the Version the
// request states (task 99). A stale Version is 409; repetitions are dropped
// and the IDs of types the library no longer has are tolerated (ADR 0024).
func (h SettingsHandlers) PutWidgetTypeOrder(w http.ResponseWriter, r *http.Request) {
	libraryID, ok := pathUUID(w, r, libraryResource)
	if !ok {
		return
	}
	var request apiv0.SetWidgetTypeOrderRequest
	if !decodeRequest(w, r, &request) {
		return
	}
	// widget_type_ids is required, as library_ids is: a client that forgets
	// the field must not wipe the order. [] is a person who placed no type.
	if request.WidgetTypeIDs == nil {
		sendProblem(w, NewBadRequest("widget_type_ids is required: send the whole order, [] for none", r.URL.Path))
		return
	}
	order, err := h.service.SetWidgetTypeOrder(r.Context(), libraryID, request.Version, request.WidgetTypeIDs)
	if err != nil {
		sendError(w, r, err)
		return
	}
	sendJSONResponse(w, http.StatusOK, newWidgetTypeOrderResponse(order))
}

// GetTagOrder handles GET /settings/projects/{project_id}/tag-order: the order
// of one project's Tags the person stated, and the Version their next write
// states (task 102). A person who never arranged this project is 200 with
// Version 0 and no Tag, never a 404.
func (h SettingsHandlers) GetTagOrder(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathUUID(w, r, projectResource)
	if !ok {
		return
	}
	order, err := h.service.TagOrder(r.Context(), projectID)
	if err != nil {
		sendError(w, r, err)
		return
	}
	sendJSONResponse(w, http.StatusOK, newTagOrderResponse(order))
}

// PutTagOrder handles PUT /settings/projects/{project_id}/tag-order: the whole
// order of that project's Tags the client shows, stored at the Version the
// request states (task 102). A stale Version is 409; repetitions are dropped
// and the IDs of Tags the project no longer has are tolerated (ADR 0024).
func (h SettingsHandlers) PutTagOrder(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathUUID(w, r, projectResource)
	if !ok {
		return
	}
	var request apiv0.SetTagOrderRequest
	if !decodeRequest(w, r, &request) {
		return
	}
	// tag_ids is required, as scene_ids is: a client that forgets the field
	// must not wipe the order. [] is a person who placed no Tag.
	if request.TagIDs == nil {
		sendProblem(w, NewBadRequest("tag_ids is required: send the whole order, [] for none", r.URL.Path))
		return
	}
	order, err := h.service.SetTagOrder(r.Context(), projectID, request.Version, request.TagIDs)
	if err != nil {
		sendError(w, r, err)
		return
	}
	sendJSONResponse(w, http.StatusOK, newTagOrderResponse(order))
}

// GetSceneOrder handles GET /settings/projects/{project_id}/scene-order: the
// order of one project's Scenes the person stated, and the Version their next
// write states (task 101). A person who never arranged this project is 200
// with Version 0 and no Scene, never a 404.
func (h SettingsHandlers) GetSceneOrder(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathUUID(w, r, projectResource)
	if !ok {
		return
	}
	order, err := h.service.SceneOrder(r.Context(), projectID)
	if err != nil {
		sendError(w, r, err)
		return
	}
	sendJSONResponse(w, http.StatusOK, newSceneOrderResponse(order))
}

// PutSceneOrder handles PUT /settings/projects/{project_id}/scene-order: the
// whole order of that project's Scenes the client shows, stored at the Version
// the request states (task 101). A stale Version is 409; repetitions are
// dropped and the IDs of Scenes the project no longer has are tolerated
// (ADR 0024).
func (h SettingsHandlers) PutSceneOrder(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathUUID(w, r, projectResource)
	if !ok {
		return
	}
	var request apiv0.SetSceneOrderRequest
	if !decodeRequest(w, r, &request) {
		return
	}
	// scene_ids is required, as library_ids is: a client that forgets the
	// field must not wipe the order. [] is a person who placed no Scene.
	if request.SceneIDs == nil {
		sendProblem(w, NewBadRequest("scene_ids is required: send the whole order, [] for none", r.URL.Path))
		return
	}
	order, err := h.service.SetSceneOrder(r.Context(), projectID, request.Version, request.SceneIDs)
	if err != nil {
		sendError(w, r, err)
		return
	}
	sendJSONResponse(w, http.StatusOK, newSceneOrderResponse(order))
}
