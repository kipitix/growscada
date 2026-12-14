package restapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	recordv0 "github.com/kipitix/growscada/contract/record/v0"
	runtimeapp "github.com/kipitix/growscada/internal/server/application/runtime"
	"github.com/kipitix/growscada/internal/server/domain/event"
	"github.com/kipitix/growscada/internal/server/domain/project"
	"github.com/kipitix/growscada/internal/server/interface/eventbus"
)

// journalStreamSafetyInterval is how often the live Journal stream reads the
// table even without a wake-up: a tag_updated or deployment_created that the
// stream missed (published before its subscription, or dropped with AtMostOnce
// delivery) must not leave the stream behind forever. Wake-ups normally make
// the wait shorter (task 42).
const journalStreamSafetyInterval = 5 * time.Second

// lastEventIDHeader is the SSE header a reconnecting client sends: the id of
// the last message it received, which for the Journal is the position to
// read after. The stream's start is ?from= first, then this header, then the
// Project's current position (task 42).
const lastEventIDHeader = "Last-Event-ID"

// JournalHandlers serves a Project's Journal on the Runtime node (task 42,
// ADR 0019): a page of entries and a live stream of them. Both are read-only
// and touch no Draft, so the stream names no client and holds no lock.
type JournalHandlers struct {
	journal  runtimeapp.JournalService
	activity runtimeapp.ActivityService
	bus      eventbus.EventBus

	closeOnce sync.Once
	closed    chan struct{}
}

// NewJournalHandler creates the handlers over the Runtime node's Journal,
// the Activity service that owns live Presence (nil when the server has no
// Runtime node) and the EventBus whose tag_updated and deployment_created wake
// the live stream.
func NewJournalHandler(journal runtimeapp.JournalService, activity runtimeapp.ActivityService, bus eventbus.EventBus) *JournalHandlers {
	return &JournalHandlers{journal: journal, activity: activity, bus: bus, closed: make(chan struct{})}
}

// Close ends every open Journal stream, so http.Server.Shutdown does not wait
// for them. Safe to call more than once.
func (h *JournalHandlers) Close() {
	h.closeOnce.Do(func() { close(h.closed) })
}

// GetJournal handles GET /projects/{project_id}/journal: a page of the
// Project's Journal entries, in the order of their positions. from is
// exclusive and defaults to 0; limit defaults to 100 and never exceeds 1000.
// A Project that is not live is 404, a position or page size the Journal
// cannot serve is 400.
func (h *JournalHandlers) GetJournal(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathUUID(w, r, projectResource)
	if !ok {
		return
	}
	from, _, ok := journalFromParam(w, r)
	if !ok {
		return
	}
	rawLimit := r.URL.Query().Get(apiv0.JournalQueryLimit)
	limit := runtimeapp.JournalPageSize
	if rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil {
			sendProblem(w, NewBadRequest(fmt.Sprintf("%s: '%s' is not a number", apiv0.JournalQueryLimit, rawLimit), r.URL.Path))
			return
		}
		limit = parsed
	}
	entries, err := h.journal.Read(r.Context(), projectID, from, limit)
	if err != nil {
		sendError(w, r, err)
		return
	}
	if entries == nil {
		entries = []recordv0.Entry{}
	}
	sendJSONResponse(w, http.StatusOK, apiv0.JournalResponse{Entries: entries})
}

// GetJournalEvents handles GET /projects/{project_id}/journal/events: the
// Project's Journal as an SSE stream. The start is ?from= (which wins), else
// Last-Event-ID, else the Project's current position, so a stream opened
// without either carries new entries alone. Each message is the entry's
// position in id and the record contract's document in data, so a reconnect
// with Last-Event-ID catches up exactly by reading the table; the live tail is
// at-most-once, so two racing commits may reach the stream out of order or one
// may be missed (ADR 0019). A project that is not live is 404 and a bad
// position is 400, both before the stream opens.
func (h *JournalHandlers) GetJournalEvents(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathUUID(w, r, projectResource)
	if !ok {
		return
	}
	query := r.URL.Query()
	rawPresence := query.Get(apiv0.JournalQueryPresence)
	if query.Has(apiv0.JournalQueryPresence) && rawPresence != "1" {
		sendProblem(w, NewBadRequest(fmt.Sprintf("%s: '%s' is not 1", apiv0.JournalQueryPresence, rawPresence), r.URL.Path))
		return
	}
	presence := rawPresence == "1"
	if presence && h.activity == nil {
		sendProblem(w, NewServiceUnavailableError("presence is not available", r.URL.Path))
		return
	}
	from, given, ok := journalStreamStart(w, r)
	if !ok {
		return
	}

	// The wake-ups are registered before the position is read: a commit
	// between the two must not be lost. They carry no data; the stream reads
	// the table.
	wake := make(chan struct{}, 1)
	notify := func(e event.Event) {
		content, ok := e.(project.ContentEvent)
		if !ok || content.ProjectID().UUID() != projectID {
			return
		}
		select {
		case wake <- struct{}{}:
		default: // a pending wake-up is enough: the stream catches up by position
		}
	}
	subscriptions := []eventbus.Subscription{
		h.bus.Subscribe(event.EventTypeTagUpdated, notify),
		h.bus.Subscribe(event.EventTypeDeploymentCreated, notify),
	}
	defer func() {
		for _, subscription := range subscriptions {
			h.bus.Unsubscribe(subscription)
		}
	}()

	last := from
	if !given {
		position, err := h.journal.Position(r.Context(), projectID)
		if err != nil {
			sendError(w, r, err)
			return
		}
		last = position
	}

	// One page is read before the stream opens: a Project that is not live
	// (or a position it cannot serve) is still a Problem Details response,
	// not a stream that starts and ends at once.
	page, err := h.journal.Read(r.Context(), projectID, last, runtimeapp.JournalPageSize)
	if err != nil {
		sendError(w, r, err)
		return
	}

	if _, ok := w.(http.Flusher); !ok {
		sendProblem(w, NewInternalError("streaming not supported", r.URL.Path))
		return
	}
	var presenceSession runtimeapp.PresenceSession
	var presenceEvents <-chan runtimeapp.PresenceEvent
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprint(w, ": connected\n\n"); err != nil {
		return
	}
	if err := http.NewResponseController(w).Flush(); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return
	}

	if err := h.writeJournalEntries(w, page); err != nil {
		return
	}
	if len(page) > 0 {
		last = page[len(page)-1].Seq
	}
	last, err = h.catchUp(r.Context(), w, projectID, last)
	if err != nil {
		return
	}
	if presence {
		// The session opens after the initial catch-up so its snapshot belongs
		// to the Deployment the client has just been brought to (ADR 0030,
		// amendment 2026-12-14).
		opened, err := h.activity.OpenPresence(r.Context(), projectID)
		if err != nil {
			return
		}
		presenceSession, presenceEvents = opened, opened.Events
		defer h.activity.ClosePresence(projectID, opened.ID)
		if err := writePresenceMessage(w, apiv0.PresenceEventSession, apiv0.PresenceSessionEvent{SessionID: presenceSession.ID}); err != nil {
			return
		}
		if err := writePresenceMessage(w, apiv0.PresenceEventSnapshot, presenceSnapshotOf(presenceSession.Snapshot)); err != nil {
			return
		}
	}

	ticker := time.NewTicker(journalStreamSafetyInterval)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-h.closed:
			return
		case event, ok := <-presenceEvents:
			if !ok {
				return
			}
			if err := h.writePresenceEvent(w, event); err != nil {
				return
			}
		case <-wake:
		case <-ticker.C:
			if err := writeSSEHeartbeat(w, http.NewResponseController(w)); err != nil {
				return
			}
		}
		last, err = h.catchUp(r.Context(), w, projectID, last)
		if err != nil {
			return
		}
	}
}

// presenceSnapshotOf maps the service's snapshot states into the API's named
// snapshot message.
func presenceSnapshotOf(states []runtimeapp.PresenceSessionState) apiv0.PresenceSnapshotEvent {
	sessions := make([]apiv0.PresenceSession, 0, len(states))
	for _, state := range states {
		session := apiv0.PresenceSession{
			SessionID: state.SessionID,
			Author:    state.Author,
			SceneID:   state.SceneID,
		}
		if state.Hover != nil {
			session.Hover = presenceTargetOf(*state.Hover)
		}
		if state.Selection != nil {
			session.Selection = presenceTargetOf(*state.Selection)
		}
		sessions = append(sessions, session)
	}
	return apiv0.PresenceSnapshotEvent{Sessions: sessions}
}

func presenceTargetOf(target runtimeapp.PresenceTarget) *apiv0.PresenceTarget {
	converted := &apiv0.PresenceTarget{}
	if target.WidgetID != nil {
		widgetID := *target.WidgetID
		converted.WidgetID = &widgetID
	}
	return converted
}

// writePresenceEvent writes one named presence event: no id line, so the
// event never moves Last-Event-ID and resume by Journal position is untouched.
func (h *JournalHandlers) writePresenceEvent(w http.ResponseWriter, event runtimeapp.PresenceEvent) error {
	var name string
	var payload any
	switch event.Kind {
	case runtimeapp.PresenceEventActivityKind:
		if event.Activity == nil {
			return nil
		}
		name = apiv0.PresenceEventActivity
		payload = apiv0.PresenceActivityEvent{SessionID: event.SessionID, Activity: *event.Activity}
	case runtimeapp.PresenceEventResetKind:
		name = apiv0.PresenceEventReset
		payload = apiv0.PresenceResetEvent{}
	case runtimeapp.PresenceEventSessionEndKind:
		name = apiv0.PresenceEventSessionEnd
		payload = apiv0.PresenceSessionEndEvent{SessionID: event.SessionID}
	default:
		return nil
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return writeSSENamedMessage(w, http.NewResponseController(w), name, data)
}

// writePresenceMessage writes one named presence message from the API's DTO.
// The session and snapshot messages are written from the handler once.
func writePresenceMessage(w http.ResponseWriter, name string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return writeSSENamedMessage(w, http.NewResponseController(w), name, data)
}

// catchUp reads the Project's Journal after last, page by page, until a page
// is empty, writing every entry, and returns the last position written. A
// failed read ends the stream: nothing can be written to it as a Problem
// Details any more.
func (h *JournalHandlers) catchUp(ctx context.Context, w http.ResponseWriter, projectID uuid.UUID, last int64) (int64, error) {
	for {
		page, err := h.journal.Read(ctx, projectID, last, runtimeapp.JournalPageSize)
		if err != nil {
			return last, err
		}
		if len(page) == 0 {
			return last, nil
		}
		if err := h.writeJournalEntries(w, page); err != nil {
			return last, err
		}
		last = page[len(page)-1].Seq
	}
}

// writeJournalEntries writes one SSE message per entry: its position as id and
// its record document as data. A message is written within eventWriteTimeout,
// so a client that stopped reading fails the stream instead of holding the
// handler.
func (h *JournalHandlers) writeJournalEntries(w http.ResponseWriter, entries []recordv0.Entry) error {
	rc := http.NewResponseController(w)
	for _, entry := range entries {
		payload, err := json.Marshal(entry)
		if err != nil {
			return err
		}
		if err := writeSSEMessage(w, rc, strconv.FormatInt(entry.Seq, 10), payload); err != nil {
			return err
		}
	}
	return nil
}

// journalFromParam reads the ?from= parameter of a Journal route: from is the
// position it names, given whether the request names one at all. A value that
// is not a non-negative number is answered with a 400, so the caller returns on
// ok == false.
func journalFromParam(w http.ResponseWriter, r *http.Request) (from int64, given, ok bool) {
	raw := r.URL.Query().Get(apiv0.JournalQueryFrom)
	if raw == "" {
		return 0, false, true
	}
	position, ok := parseJournalPosition(w, r, apiv0.JournalQueryFrom, raw)
	return position, true, ok
}

// journalStreamStart returns where the stream starts: ?from= wins over the
// Last-Event-ID header; without either the caller reads the Project's current
// position. A value that is not a non-negative number is a 400.
func journalStreamStart(w http.ResponseWriter, r *http.Request) (from int64, given, ok bool) {
	position, named, ok := journalFromParam(w, r)
	if !ok {
		return 0, false, false
	}
	if named {
		return position, true, true
	}
	if raw := r.Header.Get(lastEventIDHeader); raw != "" {
		position, ok := parseJournalPosition(w, r, lastEventIDHeader, raw)
		return position, true, ok
	}
	return 0, false, true
}

// parseJournalPosition parses a Journal position; a negative or non-numeric
// one is answered with a 400.
func parseJournalPosition(w http.ResponseWriter, r *http.Request, name, raw string) (int64, bool) {
	position, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || position < 0 {
		sendProblem(w, NewBadRequest(fmt.Sprintf("%s: '%s' is not a Journal position", name, raw), r.URL.Path))
		return 0, false
	}
	return position, true
}
