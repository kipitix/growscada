package recordv0

import "github.com/google/uuid"

// ActivityAction is what a person did on a running Deployment: the actions of
// v1 are hover, selection and opening a Scene (ADR 0030).
type ActivityAction string

const (
	ActivityActionHoverEnter ActivityAction = "hover_enter"
	ActivityActionHoverLeave ActivityAction = "hover_leave"
	ActivityActionSelect     ActivityAction = "select"
	ActivityActionDeselect   ActivityAction = "deselect"
	ActivityActionOpenScene  ActivityAction = "open_scene"
)

// ActivityActions returns every action this version writes, so a writer picks
// one of them.
func ActivityActions() []string {
	return []string{
		string(ActivityActionHoverEnter),
		string(ActivityActionHoverLeave),
		string(ActivityActionSelect),
		string(ActivityActionDeselect),
		string(ActivityActionOpenScene),
	}
}

// Activity is one immutable record of a person's action on a running
// Deployment (task 47, ADR 0030): the action, its author, its time, the
// Journal position it happened at and its target — a Scene and optionally a
// Widget of it. It is a record beside the Journal, never a Journal entry: it
// has a sequence of its own (Seq), no aggregate Version and no outbox row.
// The presence session is not part of the record: History keeps the author,
// not the connection.
type Activity struct {
	Header
	Seq        int64          `json:"seq"`
	AtPosition int64          `json:"at_position"`
	Timestamp  string         `json:"timestamp"`
	ProjectID  uuid.UUID      `json:"project_id"`
	Actor      string         `json:"actor"`
	Action     ActivityAction `json:"action"`
	SceneID    uuid.UUID      `json:"scene_id"`
	WidgetID   *uuid.UUID     `json:"widget_id,omitempty"`
}

// ActivityTarget is one active author with the object they act on: the actor,
// the Scene and, when the target is a Widget, the Widget. In an
// ActivityState's Scenes it names who opened the Scene, in Hovers who is
// hovering the object and in Selections who selected the Widget.
type ActivityTarget struct {
	Actor    string     `json:"actor"`
	SceneID  uuid.UUID  `json:"scene_id"`
	WidgetID *uuid.UUID `json:"widget_id,omitempty"`
}

// ActivityState is the active picture of a Project at a Journal position
// (task 47, ADR 0030): the position and every author still active there —
// the Scene each opened, the object each hovers and the Widget each selected.
// It is synthesized from the Activity after the last deployment boundary with
// the display caps for actions whose end was lost.
type ActivityState struct {
	Header
	ProjectID  uuid.UUID        `json:"project_id"`
	AtPosition int64            `json:"at_position"`
	Scenes     []ActivityTarget `json:"scenes"`
	Hovers     []ActivityTarget `json:"hovers"`
	Selections []ActivityTarget `json:"selections"`
}
