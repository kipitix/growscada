package apiv0

import (
	"github.com/google/uuid"

	recordv0 "github.com/kipitix/growscada/contract/record/v0"
)

// ActivityPath is the path, under a Project's path, of its Activity (task 47,
// ADR 0030): the Runtime node's record of people's actions beside the
// Journal. Reading is a state at a Journal position or a page of a period;
// writing is one reported action of a presence session.
const ActivityPath = "/activity"

// ActivityQueryAt is the query parameter of GET …/activity that asks for the
// active state at a Journal position. It is mutually exclusive with the
// period parameters From/To.
const ActivityQueryAt = "at"

// ActivityQueryFrom, ActivityQueryTo and ActivityQueryLimit are the
// parameters of GET …/activity for a period: from is required (RFC 3339), to
// defaults to now, and limit defaults to 100 and never exceeds 1000.
const (
	ActivityQueryFrom  = "from"
	ActivityQueryTo    = "to"
	ActivityQueryLimit = "limit"
)

// JournalQueryPresence is the parameter of the live Journal stream that asks
// for presence: only the value "1" turns it on; any other value is 400
// invalid_input. Without it the stream carries Journal entries alone.
const JournalQueryPresence = "presence"

// ReportActivityRequest is the body of POST …/activity: one action of a
// presence session. SessionID is the opaque session the stream issued;
// Author is the non-empty user name; Action is one of the record contract's
// actions; SceneID and the optional WidgetID name the target.
type ReportActivityRequest struct {
	SessionID string                  `json:"session_id"`
	Author    string                  `json:"author"`
	Action    recordv0.ActivityAction `json:"action"`
	SceneID   uuid.UUID               `json:"scene_id"`
	WidgetID  *uuid.UUID              `json:"widget_id,omitempty"`
}

// ActivityPageResponse is the answer of GET …/activity?from=&to=&limit=: the
// activities of the period in the order of their sequence.
type ActivityPageResponse struct {
	Activities []recordv0.Activity `json:"activities"`
}

// The names of the named SSE messages the live Journal stream carries when
// opened with presence=1. Journal entries stay unnamed messages with an id;
// presence messages are named and carry no id, so they never move
// Last-Event-ID. The names mirror the record contract's terms and API v0's
// live vocabulary (ADR 0030, amendment 2026-12-14).
const (
	PresenceEventSession    = "session"
	PresenceEventSnapshot   = "snapshot"
	PresenceEventActivity   = "activity"
	PresenceEventReset      = "reset"
	PresenceEventSessionEnd = "session_end"
)

// PresenceSessionEvent is the data of the session message: the opaque session
// the server issued to this connection.
type PresenceSessionEvent struct {
	SessionID string `json:"session_id"`
}

// PresenceTarget is one live highlight target of a session: a Widget of the
// session's current Scene, or the Scene itself when WidgetID is absent.
type PresenceTarget struct {
	WidgetID *uuid.UUID `json:"widget_id,omitempty"`
}

// PresenceSession is one live presence session as the snapshot carries it:
// its session ID, author, current Scene, hover and selection. Hover and
// Selection are absent when there is none; a present empty target means the
// Scene itself.
type PresenceSession struct {
	SessionID string          `json:"session_id"`
	Author    string          `json:"author"`
	SceneID   uuid.UUID       `json:"scene_id"`
	Hover     *PresenceTarget `json:"hover,omitempty"`
	Selection *PresenceTarget `json:"selection,omitempty"`
}

// PresenceSnapshotEvent is the data of the snapshot message: every active
// presence session of the Project when the connection opened.
type PresenceSnapshotEvent struct {
	Sessions []PresenceSession `json:"sessions"`
}

// PresenceActivityEvent is the data of the activity message: the accepted
// action (recorded with its sequence) and the session whose state moved.
type PresenceActivityEvent struct {
	SessionID string            `json:"session_id"`
	Activity  recordv0.Activity `json:"activity"`
}

// PresenceSessionEndEvent is the data of the session_end message: the session
// that ended. It is sent to the remaining sessions of the Project.
type PresenceSessionEndEvent struct {
	SessionID string `json:"session_id"`
}

// PresenceResetEvent is the data of the reset message: a Deployment happened
// and the server cleared every live highlight of the Project. It carries no
// members today; an object keeps the message extensible.
type PresenceResetEvent struct{}
