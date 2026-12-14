package restapi

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	recordv0 "github.com/kipitix/growscada/contract/record/v0"
	runtimeapp "github.com/kipitix/growscada/internal/server/application/runtime"
)

// ActivityHandlers serves a Project's Activity on the Runtime node (task 47,
// ADR 0030): reporting an action of a presence session, the active state at a
// Journal position and a page of a period. It touches no Draft and holds no
// lock.
type ActivityHandlers struct {
	activity runtimeapp.ActivityService
}

// NewActivityHandler creates the handlers over the Runtime node's Activity
// service.
func NewActivityHandler(activity runtimeapp.ActivityService) *ActivityHandlers {
	return &ActivityHandlers{activity: activity}
}

// PostActivity handles POST /projects/{project_id}/activity: 201 with the
// recorded Activity, or 204 for an action the rules deemed a no-op. A bad
// body, an unknown action or an empty author is 400; a Project that is not
// live 404; a dead session, an undeployed Project or a stale target 409.
func (h *ActivityHandlers) PostActivity(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathUUID(w, r, projectResource)
	if !ok {
		return
	}
	var request apiv0.ReportActivityRequest
	if !decodeRequest(w, r, &request) {
		return
	}
	activity, recorded, err := h.activity.Report(r.Context(), projectID, runtimeapp.ReportActivityInput{
		SessionID: request.SessionID,
		Author:    request.Author,
		Action:    request.Action,
		SceneID:   request.SceneID,
		WidgetID:  request.WidgetID,
	})
	if err != nil {
		sendError(w, r, err)
		return
	}
	if !recorded {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	sendJSONResponse(w, http.StatusCreated, activity)
}

// GetActivity handles GET /projects/{project_id}/activity: with ?at= it
// answers the recordv0.ActivityState at that Journal position (clamped to the
// Project's current one); with ?from=&to=&limit= it answers the activities of
// the period as {activities: [Activity]}. at and the period parameters are
// mutually exclusive; from is required for a period, to defaults to now and
// limit to 100. A malformed value is 400 invalid_input, a bad period 400
// invalid_period, a Project that is not live 404.
func (h *ActivityHandlers) GetActivity(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathUUID(w, r, projectResource)
	if !ok {
		return
	}
	query := r.URL.Query()
	rawAt := query.Get(apiv0.ActivityQueryAt)
	_, hasFrom := query[apiv0.ActivityQueryFrom]
	_, hasTo := query[apiv0.ActivityQueryTo]
	if rawAt != "" && (hasFrom || hasTo) {
		sendProblem(w, NewBadRequest("at and from/to are mutually exclusive", r.URL.Path))
		return
	}
	if rawAt != "" {
		at, err := strconv.ParseInt(rawAt, 10, 64)
		if err != nil {
			sendProblem(w, NewBadRequest(fmt.Sprintf("%s: '%s' is not a number", apiv0.ActivityQueryAt, rawAt), r.URL.Path))
			return
		}
		state, err := h.activity.StateAt(r.Context(), projectID, at)
		if err != nil {
			sendError(w, r, err)
			return
		}
		sendJSONResponse(w, http.StatusOK, state)
		return
	}

	rawFrom := query.Get(apiv0.ActivityQueryFrom)
	if rawFrom == "" {
		sendProblem(w, NewBadRequest(fmt.Sprintf("%s is required", apiv0.ActivityQueryFrom), r.URL.Path))
		return
	}
	from, err := time.Parse(time.RFC3339, rawFrom)
	if err != nil {
		sendProblem(w, NewBadRequest(fmt.Sprintf("%s: '%s' is not an RFC 3339 time", apiv0.ActivityQueryFrom, rawFrom), r.URL.Path))
		return
	}
	var to time.Time
	if rawTo := query.Get(apiv0.ActivityQueryTo); rawTo != "" {
		parsed, err := time.Parse(time.RFC3339, rawTo)
		if err != nil {
			sendProblem(w, NewBadRequest(fmt.Sprintf("%s: '%s' is not an RFC 3339 time", apiv0.ActivityQueryTo, rawTo), r.URL.Path))
			return
		}
		to = parsed
	}
	limit := runtimeapp.JournalPageSize
	if rawLimit := query.Get(apiv0.ActivityQueryLimit); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil {
			sendProblem(w, NewBadRequest(fmt.Sprintf("%s: '%s' is not a number", apiv0.ActivityQueryLimit, rawLimit), r.URL.Path))
			return
		}
		limit = parsed
	}
	activities, err := h.activity.Page(r.Context(), projectID, from, to, limit)
	if err != nil {
		sendError(w, r, err)
		return
	}
	if activities == nil {
		activities = []recordv0.Activity{}
	}
	sendJSONResponse(w, http.StatusOK, apiv0.ActivityPageResponse{Activities: activities})
}
