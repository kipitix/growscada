package apiclient

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	recordv0 "github.com/kipitix/growscada/contract/record/v0"
)

// ReportActivity sends one action of a presence session to POST
// …/activity. A no-op is recorded as false with the zero Activity; a recorded
// action is true with the Activity the server stored (its seq assigned). The
// error matches ErrNotFound for a Project that is gone and ErrConflict for a
// dead session, an undeployed Project or a stale target.
func (p *ProjectClient) ReportActivity(ctx context.Context, sessionID, author string, action recordv0.ActivityAction, sceneID uuid.UUID, widgetID *uuid.UUID) (recordv0.Activity, bool, error) {
	request := apiv0.ReportActivityRequest{
		SessionID: sessionID,
		Author:    author,
		Action:    action,
		SceneID:   sceneID,
		WidgetID:  widgetID,
	}
	body, err := json.Marshal(request)
	if err != nil {
		return recordv0.Activity{}, false, err
	}
	data, _, err := p.c.doBytes(ctx, http.MethodPost, p.prefix+apiv0.ActivityPath, body, http.StatusCreated, http.StatusNoContent)
	if err != nil {
		return recordv0.Activity{}, false, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return recordv0.Activity{}, false, nil
	}
	var activity recordv0.Activity
	if err := json.Unmarshal(data, &activity); err != nil {
		return recordv0.Activity{}, false, err
	}
	return activity, true, nil
}

// ActivityStateAt returns the active picture at Journal position at
// (GET …/activity?at=<position>): the position clamped to the Project's
// current one and the active authors' Scene, hover and selection, with the
// display caps applied (task 47, ADR 0030).
func (p *ProjectClient) ActivityStateAt(ctx context.Context, at int64) (recordv0.ActivityState, error) {
	var state recordv0.ActivityState
	query := url.Values{apiv0.ActivityQueryAt: {strconv.FormatInt(at, 10)}}
	err := p.do(ctx, http.MethodGet, apiv0.ActivityPath+"?"+query.Encode(), nil, http.StatusOK, &state)
	return state, err
}

// ActivityPage returns the Project's activities in the period [from, to]
// (GET …/activity?from=&to=&limit=), in the order of their sequence. A zero
// to lets the server default it to now; a zero limit lets it default to 100.
func (p *ProjectClient) ActivityPage(ctx context.Context, from, to time.Time, limit int) ([]recordv0.Activity, error) {
	query := url.Values{apiv0.ActivityQueryFrom: {from.UTC().Format(time.RFC3339)}}
	if !to.IsZero() {
		query.Set(apiv0.ActivityQueryTo, to.UTC().Format(time.RFC3339))
	}
	if limit > 0 {
		query.Set(apiv0.ActivityQueryLimit, strconv.Itoa(limit))
	}
	var page apiv0.ActivityPageResponse
	err := p.do(ctx, http.MethodGet, apiv0.ActivityPath+"?"+query.Encode(), nil, http.StatusOK, &page)
	return page.Activities, err
}

// PresenceEvent is one parsed named SSE message of the live Journal stream
// opened with presence=1. Kind is one of the apiv0.PresenceEvent* names;
// SessionID is set for session, activity and session_end; Sessions for
// snapshot; Activity for activity.
type PresenceEvent struct {
	Kind      string
	SessionID string
	Sessions  []apiv0.PresenceSession
	Activity  *recordv0.Activity
}

// ParsePresenceEvent reads the data of one named presence message tolerantly
// (ADR 0005): a kind this reader does not know or malformed JSON is not an
// event. Journal entries arrive as unnamed messages and are read by
// ParseEntry; presence messages carry no id and never move Last-Event-ID.
func ParsePresenceEvent(eventName, data string) (PresenceEvent, bool) {
	switch eventName {
	case apiv0.PresenceEventSession:
		var payload apiv0.PresenceSessionEvent
		if err := json.Unmarshal([]byte(data), &payload); err != nil || payload.SessionID == "" {
			return PresenceEvent{}, false
		}
		return PresenceEvent{Kind: eventName, SessionID: payload.SessionID}, true
	case apiv0.PresenceEventSnapshot:
		var payload apiv0.PresenceSnapshotEvent
		if err := json.Unmarshal([]byte(data), &payload); err != nil {
			return PresenceEvent{}, false
		}
		if payload.Sessions == nil {
			payload.Sessions = []apiv0.PresenceSession{}
		}
		return PresenceEvent{Kind: eventName, Sessions: payload.Sessions}, true
	case apiv0.PresenceEventActivity:
		var payload apiv0.PresenceActivityEvent
		if err := json.Unmarshal([]byte(data), &payload); err != nil {
			return PresenceEvent{}, false
		}
		if payload.SessionID == "" || payload.Activity.Seq <= 0 || payload.Activity.Action == "" {
			return PresenceEvent{}, false
		}
		activity := payload.Activity
		return PresenceEvent{Kind: eventName, SessionID: payload.SessionID, Activity: &activity}, true
	case apiv0.PresenceEventReset:
		var payload apiv0.PresenceResetEvent
		if err := json.Unmarshal([]byte(data), &payload); err != nil {
			return PresenceEvent{}, false
		}
		return PresenceEvent{Kind: eventName}, true
	case apiv0.PresenceEventSessionEnd:
		var payload apiv0.PresenceSessionEndEvent
		if err := json.Unmarshal([]byte(data), &payload); err != nil || payload.SessionID == "" {
			return PresenceEvent{}, false
		}
		return PresenceEvent{Kind: eventName, SessionID: payload.SessionID}, true
	default:
		return PresenceEvent{}, false
	}
}
