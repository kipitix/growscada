package player

import (
	"context"
	"errors"
	"time"

	"github.com/maxence-charriere/go-app/v11/pkg/app"

	"github.com/kipitix/growscada/contract/record/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// replayPageSize bounds one Journal read. Replaying a long period walks pages
// from the Checkpoint to the cursor; it never asks the server for the whole
// retained Journal at once.
const replayPageSize = 1000

// ReplaySource is History's Source. It replays the Journal after a starting
// state up to a cursor, then follows the live Journal stream. The stream is a
// notification of new positions: the entries themselves are read from the
// table, so an at-most-once live delivery cannot leave a hole in History's log
// (ADR 0019). While the cursor is in the past, new entries extend the scale but
// are not applied to the Player; at the live edge they are.
type ReplaySource struct {
	project *apiclient.ProjectClient
	observe func(recordv0.Entry)
	onError func(error)
	// newLive is the notifier of new positions. A test replaces it; production
	// uses the browser's Journal EventSource.
	newLive func(*apiclient.ProjectClient) Source

	// until is the cursor this open replays to; follow says the cursor is at the
	// live edge and must move with entries read after it.
	until  int64
	follow bool

	ctx        app.Context
	events     Events
	live       Source
	generation uint64
	// known is the last contiguous position read from the Journal for the live
	// tail. pending is the greatest position a stream notification asked for.
	known   int64
	pending int64
	reading bool
	// failing is set by a read that failed and cleared by the next one that
	// succeeds, which reports Alive to the Player.
	failing bool
	// after schedules a retry of a failed tail read on the UI goroutine;
	// ctx.After by default, replaceable by a test. retryDelay is its backoff,
	// reset by a read that succeeds.
	after          func(time.Duration, func())
	retryDelay     time.Duration
	retryScheduled bool
}

// NewReplaySource creates the replayed Journal source of one Project. observe
// sees every entry read, including the live tail while the cursor is paused;
// onError reports a failed read without making the Player jump to the present.
func NewReplaySource(project *apiclient.ProjectClient, observe func(recordv0.Entry), onError func(error)) *ReplaySource {
	return &ReplaySource{
		project: project,
		observe: observe,
		onError: onError,
		newLive: func(project *apiclient.ProjectClient) Source { return NewLiveSource(project) },
	}
}

// ReplayTo sets the cursor the next Open replays to and whether that cursor
// follows the live edge. It is called before Player.Start opens the Source.
func (s *ReplaySource) ReplayTo(until int64, follow bool) {
	s.until, s.follow = until, follow
}

// Follow changes whether live-tail entries reach the Player without reopening
// the Source. History uses it when a forward replay reaches the live edge.
func (s *ReplaySource) Follow(follow bool) {
	s.follow = follow
}

// Open starts after from, replays to the cursor set by Seek, and then opens the
// live notifier. A replaced open's reads and callbacks are ignored.
func (s *ReplaySource) Open(ctx app.Context, from int64, events Events) {
	s.Close()
	s.generation++
	gen := s.generation
	s.ctx, s.events = ctx, events
	if s.after == nil {
		s.after = func(delay time.Duration, callback func()) {
			ctx.After(delay, func(app.Context) { callback() })
		}
	}
	s.known, s.pending, s.reading = from, from, false
	if s.until > from {
		s.readReplayPage(gen, from, s.until)
		return
	}
	s.openLive(gen, from)
}

// Close ends the live notifier and drops whatever a Journal read still
// delivers. A later Open reuses the source with its current Seek target.
func (s *ReplaySource) Close() {
	s.generation++
	if s.live != nil {
		s.live.Close()
		s.live = nil
	}
}

// readReplayPage reads one page after from and delivers the entries up to until
// on the UI goroutine. The next page is started only after this one has been
// applied, preserving the Journal's order.
func (s *ReplaySource) readReplayPage(gen uint64, from, until int64) {
	s.readJournalPage(gen, from, func(entries []recordv0.Entry) {
		position := from
		exhausted := false
		for _, entry := range entries {
			if entry.Seq <= position {
				continue
			}
			if entry.Seq > until {
				exhausted = true
				break
			}
			s.deliver(entry, true)
			position = entry.Seq
		}
		switch {
		case position >= until, exhausted, position == from, len(entries) < replayPageSize:
			s.openLive(gen, position)
		default:
			s.readReplayPage(gen, position, until)
		}
	})
}

// openLive opens the position notifier after from. Its payload is not trusted
// as the log: it asks refresh to read every entry through that position from
// the table, including any positions an at-most-once delivery skipped.
func (s *ReplaySource) openLive(gen uint64, from int64) {
	if gen != s.generation {
		return
	}
	s.known, s.pending, s.reading = from, from, false
	live := s.newLive(s.project)
	s.live = live
	live.Open(s.ctx, from, Events{
		Entry: func(entry recordv0.Entry) { s.refresh(gen, entry.Seq) },
		Opened: func() {
			if gen == s.generation && s.events.Opened != nil {
				s.events.Opened()
			}
		},
		Lost: func(exhausted bool) {
			if gen == s.generation && s.events.Lost != nil {
				s.events.Lost(exhausted)
			}
		},
	})
}

// refresh coalesces position notifications while one Journal read is in
// flight. A later notification reruns the read if it asked for a position the
// current page did not reach.
func (s *ReplaySource) refresh(gen uint64, position int64) {
	if gen != s.generation || position <= s.known {
		return
	}
	if position > s.pending {
		s.pending = position
	}
	if s.reading {
		return
	}
	s.reading = true
	s.readLivePage(gen)
}

// readLivePage reads the table after the last contiguous position. Every entry
// extends History's log; only a cursor at the live edge also applies it to the
// Player.
func (s *ReplaySource) readLivePage(gen uint64) {
	from := s.known
	s.readJournalPage(gen, from, func(entries []recordv0.Entry) {
		s.reading = false
		advanced := false
		for _, entry := range entries {
			if entry.Seq <= s.known {
				continue
			}
			s.deliver(entry, s.follow)
			s.known = entry.Seq
			if entry.Seq > s.pending {
				s.pending = entry.Seq
			}
			advanced = true
		}
		if advanced && s.known < s.pending {
			// A short page can still miss a notified position that committed
			// after this read started: keep reading until it is reached, not
			// only while a full page suggests more rows.
			s.reading = true
			s.readLivePage(gen)
		}
	})
}

// readJournalPage owns the shared Async/Call/Dispatch, generation and error
// shape. Replay and live-tail reads differ only in what they do with a page.
func (s *ReplaySource) readJournalPage(gen uint64, from int64, onPage func([]recordv0.Entry)) {
	uiutil.Call(s.ctx, func(c context.Context) ([]recordv0.Entry, error) {
		return s.project.Journal(c, from, replayPageSize)
	}, func(_ app.Context, entries []recordv0.Entry) {
		if gen != s.generation {
			return
		}
		if s.failing {
			s.failing = false
			if s.events.Alive != nil {
				s.events.Alive()
			}
		}
		s.retryDelay = 0
		onPage(entries)
	}, func(_ app.Context, err error) {
		if gen == s.generation {
			s.failed(err)
		}
	})
}

func (s *ReplaySource) deliver(entry recordv0.Entry, toPlayer bool) {
	if s.observe != nil {
		s.observe(entry)
	}
	if toPlayer && s.events.Entry != nil {
		s.events.Entry(entry)
	}
}

// failed reports a read failure and marks the Player disconnected. Before the
// live notifier opens there is nothing that would retry the replay, and only
// the owner's reconnect can reread the cursor: that is an exhausted loss. With
// the notifier open the loss is retryable, so the source rereads the tail
// itself after a backoff; the first read that answers reports Alive.
func (s *ReplaySource) failed(err error) {
	gen := s.generation
	s.reading = false
	s.failing = true
	if errors.Is(err, apiclient.ErrNotFound) {
		s.ctx.NewActionWithValue(uiutil.ActionProjectGone, s.project.ID())
	}
	if s.onError != nil {
		s.onError(err)
	}
	if s.events.Lost != nil {
		s.events.Lost(s.live == nil)
	}
	if s.live != nil {
		s.scheduleTailRetry(gen)
	}
}

// scheduleTailRetry rereads the tail after a backoff. A quiet Project has no
// next entry to notify the source, so without this the Player would stay
// disconnected for good.
func (s *ReplaySource) scheduleTailRetry(gen uint64) {
	if s.retryScheduled || s.after == nil || s.pending <= s.known {
		return
	}
	s.retryScheduled = true
	if s.retryDelay < initialRetryDelay {
		s.retryDelay = initialRetryDelay
	}
	delay := s.retryDelay
	if s.retryDelay < maxRetryDelay {
		s.retryDelay *= 2
		if s.retryDelay > maxRetryDelay {
			s.retryDelay = maxRetryDelay
		}
	}
	s.after(delay, func() {
		s.retryScheduled = false
		if gen != s.generation || s.reading || s.pending <= s.known {
			return
		}
		s.reading = true
		s.readLivePage(gen)
	})
}
