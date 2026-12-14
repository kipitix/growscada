package player

import (
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
)

// eventSourceClosed is EventSource.CLOSED: the browser will not retry the
// stream, so the Player resyncs explicitly after a backoff (ADR 0020).
const eventSourceClosed = 2

// LiveSource is Operation's entry source: the browser's EventSource over the
// Project's Journal stream (GET …/journal/events?from=<position>, ADR 0020).
// With presence it opens the same stream with presence=1 (task 47, ADR 0030):
// journal entries stay unnamed onmessage messages, while the named presence
// events (session, snapshot, activity, reset, session_end) are handed to the
// Presence callback and never move Last-Event-ID (they have no id). It reports
// what the stream does and does not decide what the entries mean: the Player
// applies them and owns the resync. A browser retries a dropped stream by
// itself from the same position, which catches up exactly from the table
// (ADR 0019); once it gives up, the Player does a full resync.
//
// Outside a browser (the host engine of the UI tests) there is no
// EventSource, and Open follows nothing: a test supplies its own Source.
type LiveSource struct {
	project  *apiclient.ProjectClient
	presence bool

	source    app.Value
	onMessage app.Func
	onOpen    app.Func
	onError   app.Func
	named     []app.Func
	closed    bool
}

// WithPresence makes the source open the stream with presence=1. It is set
// before Open; Operation turns it on when a user name is set, History keeps
// it off.
func (s *LiveSource) WithPresence(presence bool) *LiveSource {
	s.presence = presence
	return s
}

// NewLiveSource creates the live Journal source of one Project.
func NewLiveSource(project *apiclient.ProjectClient) *LiveSource {
	return &LiveSource{project: project}
}

// Open subscribes to the Project's Journal stream after position from,
// replacing a stream it had open.
func (s *LiveSource) Open(ctx app.Context, from int64, events Events) {
	s.Close()
	s.closed = false

	constructor := app.Window().Get("EventSource")
	if !constructor.Truthy() {
		return
	}

	s.onMessage = app.FuncOf(func(this app.Value, args []app.Value) any {
		data := args[0].Get("data").String()
		ctx.Dispatch(func(app.Context) {
			if s.closed || events.Entry == nil {
				return
			}
			if entry, ok := apiclient.ParseEntry(data); ok {
				events.Entry(entry)
			}
		})
		return nil
	})
	s.onOpen = app.FuncOf(func(app.Value, []app.Value) any {
		ctx.Dispatch(func(app.Context) {
			if !s.closed && events.Opened != nil {
				events.Opened()
			}
		})
		return nil
	})
	s.onError = app.FuncOf(func(app.Value, []app.Value) any {
		ctx.Dispatch(func(app.Context) {
			if s.closed || events.Lost == nil {
				return
			}
			// CONNECTING: the browser retries the same URL by itself.
			// CLOSED: it gave up, and the Player resyncs.
			events.Lost(s.source.Get("readyState").Int() == eventSourceClosed)
		})
		return nil
	})

	s.source = constructor.New(s.project.JournalEventsURL(from, s.presence))
	s.source.Set("onmessage", s.onMessage)
	s.source.Set("onopen", s.onOpen)
	s.source.Set("onerror", s.onError)
	if s.presence {
		for _, name := range []string{
			apiv0.PresenceEventSession, apiv0.PresenceEventSnapshot, apiv0.PresenceEventActivity,
			apiv0.PresenceEventReset, apiv0.PresenceEventSessionEnd,
		} {
			eventName := name
			listener := app.FuncOf(func(_ app.Value, args []app.Value) any {
				data := args[0].Get("data").String()
				ctx.Dispatch(func(app.Context) {
					if s.closed || events.Presence == nil {
						return
					}
					if ev, ok := apiclient.ParsePresenceEvent(eventName, data); ok {
						events.Presence(ev)
					}
				})
				return nil
			})
			s.named = append(s.named, listener)
			s.source.Call("addEventListener", eventName, listener)
		}
	}
}

// Close ends the stream; safe on nil and more than once.
func (s *LiveSource) Close() {
	if s == nil || s.closed {
		return
	}
	s.closed = true
	if s.source != nil {
		s.source.Call("close")
	}
	if s.onMessage != nil {
		s.onMessage.Release()
		s.onOpen.Release()
		s.onError.Release()
	}
	for _, listener := range s.named {
		listener.Release()
	}
	s.named = nil
}
