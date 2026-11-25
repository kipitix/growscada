package player

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"

	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	recordv0 "github.com/kipitix/growscada/contract/record/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/uitest"
)

type replayHost struct {
	app.Compo
	source      *ReplaySource
	from        int64
	events      Events
	ctx         app.Context
	openOnMount bool
}

func (h *replayHost) OnPreRender(ctx app.Context) {
	h.ctx = ctx
	if h.openOnMount {
		h.source.Open(ctx, h.from, h.events)
	}
}

type replayLive struct {
	from   int64
	events Events
	closed bool
}

func (s *replayLive) Open(_ app.Context, from int64, events Events) {
	s.from, s.events, s.closed = from, events, false
}

func (s *replayLive) Close() { s.closed = true }

func (s *replayLive) notify(seq int64) {
	s.events.Entry(tagEntry(seq, id("speed"), "42", "good"))
}

type replayJournal struct {
	mu      sync.Mutex
	entries []recordv0.Entry
	fail    bool
}

func (j *replayJournal) set(entries []recordv0.Entry) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.entries = entries
}

func (j *replayJournal) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.fail {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	from, _ := strconv.ParseInt(r.URL.Query().Get("from"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	entries := make([]recordv0.Entry, 0, limit)
	for _, entry := range j.entries {
		if entry.Seq > from {
			entries = append(entries, entry)
			if len(entries) == limit {
				break
			}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(apiv0.JournalResponse{Entries: entries})
}

func replayFixture(t *testing.T, entries []recordv0.Entry, until int64, follow bool) (*ReplaySource, *replayLive, *replayJournal, *[]int64, *[]int64, *uitest.Engine, *replayHost) {
	t.Helper()
	journal := &replayJournal{}
	journal.set(entries)
	server := httptest.NewServer(journal)
	t.Cleanup(server.Close)
	live := &replayLive{}
	var observed, played []int64
	source := NewReplaySource(apiclient.New(server.URL, server.Client()).Project(id("project")),
		func(entry recordv0.Entry) { observed = append(observed, entry.Seq) },
		func(error) {})
	source.newLive = func(*apiclient.ProjectClient) Source { return live }
	source.Seek(until, follow)
	host := &replayHost{
		source:      source,
		events:      Events{Entry: func(entry recordv0.Entry) { played = append(played, entry.Seq) }},
		openOnMount: true,
	}
	engine := uitest.Load(t, host)
	engine.ConsumeAll()
	return source, live, journal, &observed, &played, engine, host
}

// TestReplaySource_ReplaysToCursorAndKeepsTailPaused: pages up to the cursor are
// applied in order; later entries extend the observed log without moving the
// Player until the cursor follows the live edge again.
func TestReplaySource_ReplaysToCursorAndKeepsTailPaused(t *testing.T) {
	entries := []recordv0.Entry{
		tagEntry(1, id("speed"), "1", "good"),
		tagEntry(2, id("speed"), "2", "good"),
		tagEntry(3, id("speed"), "3", "good"),
	}
	source, live, _, observed, played, engine, host := replayFixture(t, entries, 2, false)
	host.ctx.Dispatch(func(app.Context) { live.notify(3) })
	engine.ConsumeAll()

	if got := *observed; !equalSeq(got, []int64{1, 2, 3}) {
		t.Fatalf("observed = %v, want [1 2 3]", got)
	}
	if got := *played; !equalSeq(got, []int64{1, 2}) {
		t.Fatalf("played = %v, want [1 2]", got)
	}
	if live.from != 2 {
		t.Errorf("live notifier starts at %d, want 2", live.from)
	}

	source.Seek(3, true)
	host.ctx.Dispatch(func(app.Context) { source.Open(host.ctx, 2, host.events) })
	engine.ConsumeAll()
	host.ctx.Dispatch(func(app.Context) { live.notify(3) })
	engine.ConsumeAll()
	if got := *played; !equalSeq(got, []int64{1, 2, 3}) {
		t.Fatalf("followed played = %v, want [1 2 3]", got)
	}
}

// TestReplaySource_LiveNotificationFillsSkippedPositions: History trusts the
// table, not the at-most-once stream payload. A notification for position 3
// reads and delivers positions 1, 2 and 3 in order.
func TestReplaySource_LiveNotificationFillsSkippedPositions(t *testing.T) {
	entries := []recordv0.Entry{
		tagEntry(1, id("speed"), "1", "good"),
		tagEntry(2, id("speed"), "2", "good"),
		tagEntry(3, id("speed"), "3", "good"),
	}
	_, live, _, observed, played, engine, host := replayFixture(t, entries, 0, true)
	host.ctx.Dispatch(func(app.Context) { live.notify(3) })
	engine.ConsumeAll()
	if got := *observed; !equalSeq(got, []int64{1, 2, 3}) {
		t.Fatalf("observed = %v, want [1 2 3]", got)
	}
	if got := *played; !equalSeq(got, []int64{1, 2, 3}) {
		t.Fatalf("played = %v, want [1 2 3]", got)
	}
}

// TestReplaySource_CloseDropsAnInFlightRead: a replaced open cannot deliver an
// old page or open a stale notifier.
func TestReplaySource_CloseDropsAnInFlightRead(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(apiv0.JournalResponse{Entries: []recordv0.Entry{
			tagEntry(1, id("speed"), "1", "good"),
		}})
	}))
	t.Cleanup(server.Close)
	live := &replayLive{}
	var observed, played []int64
	source := NewReplaySource(apiclient.New(server.URL, server.Client()).Project(id("project")),
		func(entry recordv0.Entry) { observed = append(observed, entry.Seq) },
		func(error) {})
	source.newLive = func(*apiclient.ProjectClient) Source { return live }
	source.Seek(1, false)
	host := &replayHost{
		source: source,
		events: Events{Entry: func(entry recordv0.Entry) { played = append(played, entry.Seq) }},
	}
	engine := uitest.Load(t, host)
	host.ctx.Dispatch(func(app.Context) {
		source.Open(host.ctx, 0, host.events)
		source.Close()
	})
	engine.ConsumeAll()
	if len(observed) != 0 || len(played) != 0 {
		t.Fatalf("a closed replay delivered observed=%v played=%v", observed, played)
	}
	if live.from != 0 {
		t.Errorf("a stale read opened the notifier at %d", live.from)
	}
}

func equalSeq(got, want []int64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
