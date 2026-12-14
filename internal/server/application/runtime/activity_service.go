package runtime

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	recordv0 "github.com/kipitix/growscada/contract/record/v0"
)

// The display caps of an action whose explicit end was lost: History shows a
// hover as active for at most ActivityHoverCap and a selection or opened Scene
// for at most ActivitySelectionCap (task 47, ADR 0030).
const (
	ActivityHoverCap     = 10 * time.Second
	ActivitySelectionCap = 5 * time.Minute
	// presenceChannelSize is the outgoing buffer of one presence session. A
	// client that cannot drain it is dropped instead of blocking the others.
	presenceChannelSize = 64
)

// The errors Activity refusal returns besides ErrInvalidInput and
// project.ErrProjectNotFound.
var (
	// ErrPresenceSessionExpired: the session is unknown, belongs to another
	// Project or has already ended.
	ErrPresenceSessionExpired = errors.New("presence session expired")
	// ErrProjectNotDeployed: the Project runs no Deployment, so it has no
	// targets to highlight.
	ErrProjectNotDeployed = errors.New("project not deployed")
	// ErrStaleTarget: the Scene or Widget is not in the Deployment in force at
	// the action's Journal position, or the Scene is not the session's current
	// one. The client resyncs.
	ErrStaleTarget = errors.New("stale target")
	// ErrInvalidPeriod: the activity period has from >= to or from in the
	// future.
	ErrInvalidPeriod = errors.New("invalid period")
)

// ReportActivityInput is one action a presence session reports. SessionID is
// the opaque session the stream issued; Actor is the non-empty user name.
type ReportActivityInput struct {
	SessionID string
	Author    string
	Action    recordv0.ActivityAction
	SceneID   uuid.UUID
	WidgetID  *uuid.UUID
}

// ActivityRepository is the Runtime node's store of Activity: rows of
// runtime.activities beside the Journal (task 47, ADR 0030).
type ActivityRepository interface {
	// Insert appends one Activity and returns it with the sequence the store
	// assigned.
	Insert(ctx context.Context, activity recordv0.Activity) (recordv0.Activity, error)
	// StateAt returns the activities after the last deployment entry at or
	// before position at, recorded up to the timestamp of the last Journal entry
	// at or before at, and that reference time. A Project that is not live is
	// project.ErrProjectNotFound.
	StateAt(ctx context.Context, projectID uuid.UUID, at int64) ([]recordv0.Activity, time.Time, bool, error)
	// Page returns the activities whose timestamp is in [from, to], ordered by
	// sequence, at most limit of them.
	Page(ctx context.Context, projectID uuid.UUID, from, to time.Time, limit int) ([]recordv0.Activity, error)
}

// activityJournal is the part of JournalService the Activity service reads.
type activityJournal interface {
	Position(ctx context.Context, projectID uuid.UUID) (int64, error)
}

// activityDeployments is the part of DeploymentService the Activity service
// reads to validate a target and to check the Project is deployed.
type activityDeployments interface {
	FindCurrent(ctx context.Context, projectID uuid.UUID) (Deployment, bool, error)
}

// PresenceTarget is one live highlight target of a presence session: a Scene
// and, when the target is a Widget of it, the Widget. A nil WidgetID is the
// Scene itself.
type PresenceTarget struct {
	SceneID  uuid.UUID
	WidgetID *uuid.UUID
}

func (t PresenceTarget) same(other PresenceTarget) bool {
	if t.SceneID != other.SceneID {
		return false
	}
	if t.WidgetID == nil || other.WidgetID == nil {
		return t.WidgetID == nil && other.WidgetID == nil
	}
	return *t.WidgetID == *other.WidgetID
}

func cloneActivityTarget(sceneID uuid.UUID, widgetID *uuid.UUID) PresenceTarget {
	target := PresenceTarget{SceneID: sceneID}
	if widgetID != nil {
		id := *widgetID
		target.WidgetID = &id
	}
	return target
}

func clonePresenceTarget(target *PresenceTarget) *PresenceTarget {
	if target == nil {
		return nil
	}
	cloned := cloneActivityTarget(target.SceneID, target.WidgetID)
	return &cloned
}

// PresenceSessionState is one live session as the snapshot carries it: its
// session ID, author, current Scene, hover and selection. The author and Scene
// are zero before the session's first accepted action.
type PresenceSessionState struct {
	SessionID string
	Author    string
	SceneID   uuid.UUID
	Hover     *PresenceTarget
	Selection *PresenceTarget
}

// PresenceEventKind is the kind of one live presence event broadcast to a
// Project's sessions: an accepted activity, a Deployment reset, or a session
// ending.
type PresenceEventKind string

const (
	PresenceEventActivityKind   PresenceEventKind = "activity"
	PresenceEventResetKind      PresenceEventKind = "reset"
	PresenceEventSessionEndKind PresenceEventKind = "session_end"
)

// PresenceEvent is one event the server broadcasts to the presence sessions
// of a Project. For an activity and a session end SessionID names the acting or
// ended session; for a reset it is empty.
type PresenceEvent struct {
	Kind      PresenceEventKind
	SessionID string
	Activity  *recordv0.Activity
}

// PresenceSession is a newly opened presence session: its opaque ID, the
// snapshot of the other active sessions of the Project at that moment, and the
// channel of its subsequent presence events. The channel is closed when the
// session ends or is dropped as a slow consumer.
type PresenceSession struct {
	ID       string
	Snapshot []PresenceSessionState
	Events   <-chan PresenceEvent
}

// ActivityService is the Runtime node's Activity and Presence service (task 47,
// ADR 0030): it applies the server's highlight rules, records each accepted
// action as one Activity row, computes the History read model at a position
// and pages a period, and keeps the in-memory presence registry of the live
// Journal streams opened with presence=1. It is the Runtime node's alone: the
// Engineering node reaches it through no port.
type ActivityService interface {
	// Report applies one action of a presence session: validates the session,
	// the author, the Deployment and the target, applies the state machine,
	// records the action and broadcasts it to every session of the Project
	// (the sender included). recorded is false for a no-op, which records and
	// broadcasts nothing. Errors: ErrInvalidInput for bad input,
	// project.ErrProjectNotFound for a Project that is not live,
	// ErrPresenceSessionExpired, ErrProjectNotDeployed and ErrStaleTarget.
	Report(ctx context.Context, projectID uuid.UUID, input ReportActivityInput) (activity recordv0.Activity, recorded bool, err error)
	// StateAt returns the active picture at Journal position at: clamped to
	// the Project's current position, synthesized from the Activity after the
	// last deployment entry, with the display caps applied relative to the
	// position's time. A negative at is ErrInvalidInput.
	StateAt(ctx context.Context, projectID uuid.UUID, at int64) (recordv0.ActivityState, error)
	// Page returns the Project's activities whose timestamp is in [from, to],
	// from at or before to, to defaulting to now (zero), in the order of their
	// sequence, at most limit of them. from < to and from not in the future are
	// required (ErrInvalidPeriod); a limit outside (0, JournalMaxPageSize] is
	// ErrInvalidInput.
	Page(ctx context.Context, projectID uuid.UUID, from, to time.Time, limit int) ([]recordv0.Activity, error)
	// OpenPresence issues a new presence session to a live Project's stream: it
	// returns the session's ID, the snapshot of active sessions and the channel
	// of its events.
	OpenPresence(ctx context.Context, projectID uuid.UUID) (PresenceSession, error)
	// ClosePresence ends one session and broadcasts session_end to the
	// remaining sessions of the Project. Closing an unknown or already ended
	// session is a no-op.
	ClosePresence(projectID uuid.UUID, sessionID string)
	// Reset clears every session's Scene, hover and selection of the Project
	// and broadcasts reset to all its sessions, because a Deployment happened
	// (ADR 0030).
	Reset(projectID uuid.UUID)
}

type activityServiceImpl struct {
	activities  ActivityRepository
	journal     activityJournal
	deployments activityDeployments
	now         func() time.Time

	mu       sync.Mutex
	sessions map[uuid.UUID]map[string]*presenceSession
}

type presenceSession struct {
	id        string
	author    string
	sceneID   uuid.UUID
	hover     *PresenceTarget
	selection *PresenceTarget
	events    chan PresenceEvent
	closed    bool
}

func (s *presenceSession) active() bool {
	return s.sceneID != uuid.Nil || s.hover != nil || s.selection != nil
}

func (s *presenceSession) state() PresenceSessionState {
	return PresenceSessionState{
		SessionID: s.id,
		Author:    s.author,
		SceneID:   s.sceneID,
		Hover:     clonePresenceTarget(s.hover),
		Selection: clonePresenceTarget(s.selection),
	}
}

var _ ActivityService = (*activityServiceImpl)(nil)

// NewActivityService returns the Activity and Presence service over its
// repository, the Journal's position and the Deployments' current state.
func NewActivityService(activities ActivityRepository, journal activityJournal, deployments activityDeployments) ActivityService {
	return &activityServiceImpl{
		activities:  activities,
		journal:     journal,
		deployments: deployments,
		now:         time.Now,
		sessions:    make(map[uuid.UUID]map[string]*presenceSession),
	}
}

func (s *activityServiceImpl) Report(ctx context.Context, projectID uuid.UUID, input ReportActivityInput) (recordv0.Activity, bool, error) {
	if err := validateReportInput(input); err != nil {
		return recordv0.Activity{}, false, err
	}
	actor := strings.TrimSpace(input.Author)
	position, err := s.journal.Position(ctx, projectID)
	if err != nil {
		return recordv0.Activity{}, false, fmt.Errorf("cannot report activity of project %s: journal position: %w", projectID, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	session := s.sessions[projectID][input.SessionID]
	if session == nil || session.closed {
		return recordv0.Activity{}, false, fmt.Errorf("%w: project %s session %q", ErrPresenceSessionExpired, projectID, input.SessionID)
	}
	deployment, deployed, err := s.deployments.FindCurrent(ctx, projectID)
	if err != nil {
		return recordv0.Activity{}, false, fmt.Errorf("cannot report activity of project %s: deployment: %w", projectID, err)
	}
	if !deployed {
		return recordv0.Activity{}, false, fmt.Errorf("%w: project %s", ErrProjectNotDeployed, projectID)
	}
	if !targetExists(deploymentContent(deployment.Content), input.SceneID, input.WidgetID) {
		return recordv0.Activity{}, false, fmt.Errorf("%w: scene %s widget %v of project %s", ErrStaleTarget, input.SceneID, input.WidgetID, projectID)
	}

	target := cloneActivityTarget(input.SceneID, input.WidgetID)
	nextScene, nextHover, nextSelection := session.sceneID, clonePresenceTarget(session.hover), clonePresenceTarget(session.selection)
	recorded := true
	switch input.Action {
	case recordv0.ActivityActionOpenScene:
		if session.sceneID == input.SceneID {
			recorded = false
		} else {
			nextScene, nextHover, nextSelection = input.SceneID, nil, nil
		}
	case recordv0.ActivityActionHoverEnter:
		if session.sceneID != input.SceneID {
			return recordv0.Activity{}, false, fmt.Errorf("%w: hover scene %s is not the session scene %s", ErrStaleTarget, input.SceneID, session.sceneID)
		}
		if session.hover != nil && session.hover.same(target) {
			recorded = false
		} else {
			nextHover = &target
		}
	case recordv0.ActivityActionHoverLeave:
		if session.sceneID != input.SceneID || session.hover == nil || !session.hover.same(target) {
			recorded = false
		} else {
			nextHover = nil
		}
	case recordv0.ActivityActionSelect:
		if session.sceneID != input.SceneID {
			return recordv0.Activity{}, false, fmt.Errorf("%w: select scene %s is not the session scene %s", ErrStaleTarget, input.SceneID, session.sceneID)
		}
		if session.selection != nil && session.selection.same(target) {
			recorded = false
		} else {
			nextSelection = &target
		}
	case recordv0.ActivityActionDeselect:
		if session.sceneID != input.SceneID || session.selection == nil || !session.selection.same(target) {
			recorded = false
		} else {
			nextSelection = nil
		}
	}
	if !recorded {
		return recordv0.Activity{}, false, nil
	}

	activity := recordv0.Activity{
		Header:     recordv0.Header{SchemaVersion: recordv0.SchemaVersion()},
		AtPosition: position,
		Timestamp:  s.now().UTC().Format(time.RFC3339),
		ProjectID:  projectID,
		Actor:      actor,
		Action:     input.Action,
		SceneID:    input.SceneID,
	}
	if input.WidgetID != nil {
		widgetID := *input.WidgetID
		activity.WidgetID = &widgetID
	}
	stored, err := s.activities.Insert(ctx, activity)
	if err != nil {
		return recordv0.Activity{}, false, fmt.Errorf("cannot store activity of project %s: %w", projectID, err)
	}
	session.author = actor
	session.sceneID, session.hover, session.selection = nextScene, nextHover, nextSelection
	recordedActivity := stored
	s.broadcastLocked(projectID, PresenceEvent{
		Kind:      PresenceEventActivityKind,
		SessionID: session.id,
		Activity:  &recordedActivity,
	}, "")
	return stored, true, nil
}

func validateReportInput(input ReportActivityInput) error {
	if strings.TrimSpace(input.Author) == "" {
		return invalidInputField("author", errors.New("author must not be empty"))
	}
	if input.SceneID == uuid.Nil {
		return invalidInputField("scene_id", errors.New("scene_id is required"))
	}
	switch input.Action {
	case recordv0.ActivityActionHoverEnter, recordv0.ActivityActionHoverLeave:
	case recordv0.ActivityActionSelect, recordv0.ActivityActionDeselect:
		if input.WidgetID == nil || *input.WidgetID == uuid.Nil {
			return invalidInputField("widget_id", fmt.Errorf("%s needs a widget_id", input.Action))
		}
	case recordv0.ActivityActionOpenScene:
		if input.WidgetID != nil {
			return invalidInputField("widget_id", errors.New("open_scene targets a Scene, not a Widget"))
		}
	default:
		return invalidInputField("action", fmt.Errorf("unknown activity action %q", input.Action))
	}
	if input.WidgetID != nil && *input.WidgetID == uuid.Nil {
		return invalidInputField("widget_id", errors.New("widget_id must not be zero"))
	}
	return nil
}

// targetExists reports whether the Scene exists in the Deployment's document
// and, when widgetID is given, the Widget belongs to that Scene.
func targetExists(content projectFileContent, sceneID uuid.UUID, widgetID *uuid.UUID) bool {
	var foundScene bool
	var widgetFound bool
	for _, scene := range content.scenes {
		if scene.id != sceneID {
			continue
		}
		foundScene = true
		if widgetID == nil {
			return true
		}
		for _, widgetIDOfScene := range scene.widgetIDs {
			if widgetIDOfScene == *widgetID {
				widgetFound = true
				break
			}
		}
		break
	}
	return foundScene && widgetFound
}

func (s *activityServiceImpl) StateAt(ctx context.Context, projectID uuid.UUID, at int64) (recordv0.ActivityState, error) {
	if at < 0 {
		return recordv0.ActivityState{}, invalidInputField("at", fmt.Errorf("activity position %d is negative", at))
	}
	position, err := s.journal.Position(ctx, projectID)
	if err != nil {
		return recordv0.ActivityState{}, fmt.Errorf("cannot read activity state of project %s: journal position: %w", projectID, err)
	}
	if at > position {
		at = position
	}
	activities, atTime, hasTime, err := s.activities.StateAt(ctx, projectID, at)
	if err != nil {
		return recordv0.ActivityState{}, fmt.Errorf("cannot read activity state of project %s at %d: %w", projectID, at, err)
	}
	state := recordv0.ActivityState{
		Header:     recordv0.Header{SchemaVersion: recordv0.SchemaVersion()},
		ProjectID:  projectID,
		AtPosition: at,
		Scenes:     []recordv0.ActivityTarget{},
		Hovers:     []recordv0.ActivityTarget{},
		Selections: []recordv0.ActivityTarget{},
	}
	if !hasTime {
		return state, nil
	}
	return activityStateFromRecords(state, atTime, activities), nil
}

// activeTarget is one active entry while replaying the transitions.
type activeTarget struct {
	target PresenceTarget
	at     time.Time
}

type authorActivityState struct {
	scene     uuid.UUID
	sceneAt   time.Time
	hover     *activeTarget
	selection *activeTarget
}

// activityStateFromRecords synthesizes the active picture from ordered
// activity records relative to moment atTime, applying the display caps for
// entries without an explicit end. It is the History read model shared with
// PlaybackFile (ADR 0030).
func activityStateFromRecords(state recordv0.ActivityState, atTime time.Time, activities []recordv0.Activity) recordv0.ActivityState {
	authors := make(map[string]*authorActivityState)
	get := func(actor string) *authorActivityState {
		author := authors[actor]
		if author == nil {
			author = &authorActivityState{}
			authors[actor] = author
		}
		return author
	}
	for _, activity := range activities {
		at, err := time.Parse(time.RFC3339, activity.Timestamp)
		if err != nil {
			continue
		}
		author := get(activity.Actor)
		target := cloneActivityTarget(activity.SceneID, activity.WidgetID)
		switch activity.Action {
		case recordv0.ActivityActionOpenScene:
			author.scene = activity.SceneID
			author.sceneAt = at
			author.hover = nil
			author.selection = nil
		case recordv0.ActivityActionHoverEnter:
			author.hover = &activeTarget{target: target, at: at}
		case recordv0.ActivityActionHoverLeave:
			if author.hover != nil && author.hover.target.same(target) {
				author.hover = nil
			}
		case recordv0.ActivityActionSelect:
			author.selection = &activeTarget{target: target, at: at}
		case recordv0.ActivityActionDeselect:
			if author.selection != nil && author.selection.target.same(target) {
				author.selection = nil
			}
		}
	}
	for actor, author := range authors {
		if author.scene != uuid.Nil && atTime.Sub(author.sceneAt) <= ActivitySelectionCap {
			state.Scenes = append(state.Scenes, recordv0.ActivityTarget{Actor: actor, SceneID: author.scene})
		}
		if author.hover != nil && atTime.Sub(author.hover.at) <= ActivityHoverCap {
			state.Hovers = append(state.Hovers, recordv0.ActivityTarget{
				Actor: actor, SceneID: author.hover.target.SceneID, WidgetID: cloneUUIDPointer(author.hover.target.WidgetID),
			})
		}
		if author.selection != nil && atTime.Sub(author.selection.at) <= ActivitySelectionCap {
			state.Selections = append(state.Selections, recordv0.ActivityTarget{
				Actor: actor, SceneID: author.selection.target.SceneID, WidgetID: cloneUUIDPointer(author.selection.target.WidgetID),
			})
		}
	}
	sortActivityTargets(state.Scenes)
	sortActivityTargets(state.Hovers)
	sortActivityTargets(state.Selections)
	return state
}

func cloneUUIDPointer(id *uuid.UUID) *uuid.UUID {
	if id == nil {
		return nil
	}
	value := *id
	return &value
}

func sortActivityTargets(targets []recordv0.ActivityTarget) {
	sort.Slice(targets, func(i, j int) bool {
		if targets[i].Actor != targets[j].Actor {
			return targets[i].Actor < targets[j].Actor
		}
		if targets[i].SceneID != targets[j].SceneID {
			return targets[i].SceneID.String() < targets[j].SceneID.String()
		}
		left, right := "", ""
		if targets[i].WidgetID != nil {
			left = targets[i].WidgetID.String()
		}
		if targets[j].WidgetID != nil {
			right = targets[j].WidgetID.String()
		}
		return left < right
	})
}

func (s *activityServiceImpl) Page(ctx context.Context, projectID uuid.UUID, from, to time.Time, limit int) ([]recordv0.Activity, error) {
	if limit <= 0 || limit > JournalMaxPageSize {
		return nil, invalidInputField("limit", fmt.Errorf("activity page size %d is not between 1 and %d", limit, JournalMaxPageSize))
	}
	if from.IsZero() {
		return nil, invalidInputField("from", errors.New("from is required"))
	}
	now := s.now()
	if to.IsZero() {
		to = now
	}
	if !from.Before(to) {
		return nil, fmt.Errorf("%w: from %s is not before to %s", ErrInvalidPeriod, from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339))
	}
	if from.After(now) {
		return nil, fmt.Errorf("%w: from %s is in the future", ErrInvalidPeriod, from.UTC().Format(time.RFC3339))
	}
	if _, err := s.journal.Position(ctx, projectID); err != nil {
		return nil, fmt.Errorf("cannot read activity page of project %s: journal position: %w", projectID, err)
	}
	activities, err := s.activities.Page(ctx, projectID, from, to, limit)
	if err != nil {
		return nil, fmt.Errorf("cannot read activity page of project %s: %w", projectID, err)
	}
	return activities, nil
}

func (s *activityServiceImpl) OpenPresence(ctx context.Context, projectID uuid.UUID) (PresenceSession, error) {
	if _, err := s.journal.Position(ctx, projectID); err != nil {
		return PresenceSession{}, fmt.Errorf("cannot open presence of project %s: %w", projectID, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sessions := s.sessions[projectID]
	if sessions == nil {
		sessions = make(map[string]*presenceSession)
		s.sessions[projectID] = sessions
	}
	id := uuid.NewString()
	for sessions[id] != nil {
		id = uuid.NewString()
	}
	snapshot := make([]PresenceSessionState, 0, len(sessions))
	for _, session := range sessions {
		if session.closed || !session.active() {
			continue
		}
		snapshot = append(snapshot, session.state())
	}
	sort.Slice(snapshot, func(i, j int) bool { return snapshot[i].SessionID < snapshot[j].SessionID })
	events := make(chan PresenceEvent, presenceChannelSize)
	sessions[id] = &presenceSession{id: id, events: events}
	return PresenceSession{ID: id, Snapshot: snapshot, Events: events}, nil
}

func (s *activityServiceImpl) ClosePresence(projectID uuid.UUID, sessionID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sessions := s.sessions[projectID]
	session := sessions[sessionID]
	if session == nil {
		return
	}
	delete(sessions, sessionID)
	if !session.closed {
		session.closed = true
		close(session.events)
	}
	if len(sessions) == 0 {
		delete(s.sessions, projectID)
	}
	s.broadcastLocked(projectID, PresenceEvent{Kind: PresenceEventSessionEndKind, SessionID: sessionID}, "")
}

func (s *activityServiceImpl) Reset(projectID uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sessions := s.sessions[projectID]
	if len(sessions) == 0 {
		return
	}
	for _, session := range sessions {
		session.sceneID = uuid.Nil
		session.hover = nil
		session.selection = nil
	}
	s.broadcastLocked(projectID, PresenceEvent{Kind: PresenceEventResetKind}, "")
}

// broadcastLocked sends ev to every open session of the Project, except the
// one named by exclude. A session whose buffer is full is dropped rather than
// blocking the rest; the remaining sessions learn of it with session_end.
func (s *activityServiceImpl) broadcastLocked(projectID uuid.UUID, ev PresenceEvent, exclude string) {
	sessions := s.sessions[projectID]
	if len(sessions) == 0 {
		return
	}
	var dropped []string
	for id, session := range sessions {
		if id == exclude || session.closed {
			continue
		}
		select {
		case session.events <- ev:
		default:
			dropped = append(dropped, id)
		}
	}
	for _, id := range dropped {
		session := sessions[id]
		if session == nil {
			continue
		}
		delete(sessions, id)
		if !session.closed {
			session.closed = true
			close(session.events)
		}
	}
	if len(sessions) == 0 {
		delete(s.sessions, projectID)
	}
	for _, id := range dropped {
		s.broadcastLocked(projectID, PresenceEvent{Kind: PresenceEventSessionEndKind, SessionID: id}, "")
	}
}
