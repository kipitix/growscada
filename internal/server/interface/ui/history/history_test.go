package history

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	recordv0 "github.com/kipitix/growscada/contract/record/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/player"
	"github.com/kipitix/growscada/internal/server/interface/ui/uitest"
)

type mountHistory struct{ *History }

func (m mountHistory) OnPreRender(ctx app.Context) { m.OnMount(ctx) }

type historySource struct {
	from    int64
	until   int64
	follow  bool
	closed  bool
	events  player.Events
	observe func(recordv0.Entry)
}

func (s *historySource) Open(_ app.Context, from int64, events player.Events) {
	s.from, s.events, s.closed = from, events, false
}

func (s *historySource) Seek(until int64, follow bool) { s.until, s.follow = until, follow }
func (s *historySource) Follow(follow bool)            { s.follow = follow }
func (s *historySource) Close()                        { s.closed = true }

func (s *historySource) emit(entry recordv0.Entry) {
	if s.observe != nil {
		s.observe(entry)
	}
	if s.events.Entry != nil {
		s.events.Entry(entry)
	}
}

func historyEntry(seq int64, at time.Time) recordv0.Entry {
	return recordv0.Entry{
		Header:    recordv0.Header{SchemaVersion: recordv0.SchemaVersion()},
		Seq:       seq,
		Timestamp: at.Format(time.RFC3339Nano),
		ProjectID: historyProject,
		Type:      recordv0.EntryTypeTagState,
		TagState:  &recordv0.TagState{TagID: historyTag, Value: strconv.FormatInt(seq, 10), Quality: "good"},
	}
}

var (
	historyProject = uuid.NewSHA1(uuid.Nil, []byte("history-project"))
	historyTag     = uuid.NewSHA1(uuid.Nil, []byte("history-tag"))
)

type historyFixture struct {
	history *History
	source  *historySource
	engine  *uitest.Engine
}

func mountHistoryFixture(t *testing.T) *historyFixture {
	t.Helper()
	entries := []recordv0.Entry{
		historyEntry(1, time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)),
		historyEntry(2, time.Date(2026, 11, 25, 10, 1, 0, 0, time.UTC)),
		historyEntry(3, time.Date(2026, 11, 25, 10, 2, 0, 0, time.UTC)),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == apiv0.PathPrefix+apiv0.ProjectPath(historyProject.String())+apiv0.OperationPath:
			position := int64(3)
			if raw := r.URL.Query().Get(apiv0.OperationQueryAt); raw != "" {
				position, _ = strconv.ParseInt(raw, 10, 64)
				if position > 1 {
					position = 0 // a Checkpoint before the requested entry
				}
			}
			_ = json.NewEncoder(w).Encode(apiv0.OperationStateResponse{
				Position: position, TagStates: map[string]apiv0.TagStateResponse{},
			})
		case r.URL.Path == apiv0.PathPrefix+apiv0.ProjectPath(historyProject.String())+apiv0.JournalPath:
			from, _ := strconv.ParseInt(r.URL.Query().Get(apiv0.JournalQueryFrom), 10, 64)
			limit, _ := strconv.Atoi(r.URL.Query().Get(apiv0.JournalQueryLimit))
			page := make([]recordv0.Entry, 0, limit)
			for _, entry := range entries {
				if entry.Seq > from {
					page = append(page, entry)
					if len(page) == limit {
						break
					}
				}
			}
			_ = json.NewEncoder(w).Encode(apiv0.JournalResponse{Entries: page})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	source := &historySource{}
	h := New(apiclient.New(server.URL, server.Client()))
	h.newSource = func(_ *apiclient.ProjectClient, observe func(recordv0.Entry), _ func(error)) replaySource {
		source.observe = observe
		return source
	}
	h.SetProject(historyProject)
	engine := uitest.Load(t, mountHistory{h})
	return &historyFixture{history: h, source: source, engine: engine}
}

func (f *historyFixture) run(callback func()) {
	f.history.compoCtx.Dispatch(func(app.Context) { callback() })
	f.engine.ConsumeAll()
}

// TestHistory_LoadsPausesAndSeeks: the live edge is the initial cursor, a new
// entry extends the edge without moving a paused cursor, forward replay reuses
// the Player, and a backward step reads a Checkpoint.
func TestHistory_LoadsPausesAndSeeks(t *testing.T) {
	f := mountHistoryFixture(t)
	h := f.history
	if !h.loaded || h.cursor != 3 || h.live != 3 || len(h.entries) != 3 {
		t.Fatalf("loaded=%v cursor=%d live=%d entries=%d err=%q toasts=%+v, want 3/3/3", h.loaded, h.cursor, h.live, len(h.entries), h.loadErr, f.engine.TakeToasts())
	}
	if f.source.until != 3 || !f.source.follow {
		t.Fatalf("source target = %d follow=%v, want 3/true", f.source.until, f.source.follow)
	}

	f.run(func() { h.seekTo(2, true) })
	if h.cursor != 2 || h.live != 3 || f.source.until != 2 || f.source.follow {
		t.Fatalf("paused cursor=%d live=%d target=%d follow=%v, want 2/3/2/false", h.cursor, h.live, f.source.until, f.source.follow)
	}

	entry := historyEntry(4, time.Date(2026, 11, 25, 10, 3, 0, 0, time.UTC))
	f.run(func() { h.recordEntry(entry) })
	if h.cursor != 2 || h.live != 4 {
		t.Fatalf("live tail moved paused cursor: cursor=%d live=%d", h.cursor, h.live)
	}

	f.run(func() { h.seekTo(4, true) })
	if h.cursor != 4 || h.player.Position() != 4 || !f.source.follow {
		t.Fatalf("forward replay cursor=%d player=%d follow=%v, want 4/4/true", h.cursor, h.player.Position(), f.source.follow)
	}

	live := historyEntry(5, time.Date(2026, 11, 25, 10, 4, 0, 0, time.UTC))
	f.run(func() { f.source.emit(live) })
	if h.cursor != 5 || h.live != 5 || h.player.Position() != 5 {
		t.Fatalf("live follow cursor=%d live=%d player=%d, want 5/5/5", h.cursor, h.live, h.player.Position())
	}

	f.run(func() { h.step(-1) })
	if h.cursor != 4 || f.source.until != 4 || f.source.follow {
		t.Fatalf("backward step cursor=%d target=%d follow=%v, want 4/4/false", h.cursor, f.source.until, f.source.follow)
	}
}

// TestHistory_EntriesPlayback: one tick advances exactly one entry and stops at
// the live edge.
func TestHistory_EntriesPlayback(t *testing.T) {
	f := mountHistoryFixture(t)
	h := f.history
	f.run(func() { h.seekTo(1, true) })
	var scheduled []func()
	h.after = func(_ time.Duration, callback func()) { scheduled = append(scheduled, callback) }
	f.run(func() {
		h.setPlayback(h.compoCtx, playbackEntries)
		h.togglePlayback()
	})
	if !h.playing || len(scheduled) != 1 {
		t.Fatalf("playing=%v scheduled=%d, want true/1", h.playing, len(scheduled))
	}
	f.engine.ConsumeAll()
	scheduled[0]()
	if h.cursor != 2 || !h.playing {
		t.Fatalf("first tick cursor=%d playing=%v, want 2/true", h.cursor, h.playing)
	}
	scheduled[1]()
	if h.cursor != 3 || !h.playing {
		t.Fatalf("second tick cursor=%d playing=%v, want 3/true", h.cursor, h.playing)
	}
	scheduled[2]()
	if h.cursor != 3 || h.playing {
		t.Fatalf("live edge cursor=%d playing=%v, want 3/false", h.cursor, h.playing)
	}
}

// TestHistory_TimePlayback: wall-clock playback at ×600 crosses a ten-minute
// gap in one second and stops at the live edge.
func TestHistory_TimePlayback(t *testing.T) {
	f := mountHistoryFixture(t)
	h := f.history
	f.run(func() { h.seekTo(1, true) })
	now := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return now }
	var scheduled []func()
	h.after = func(_ time.Duration, callback func()) { scheduled = append(scheduled, callback) }
	f.run(func() {
		h.speed = 600
		h.togglePlayback()
	})
	now = now.Add(time.Second)
	scheduled[0]()
	if h.cursor != 3 || h.playing {
		t.Fatalf("time playback cursor=%d playing=%v, want 3/false", h.cursor, h.playing)
	}
}

func TestJournalSummary_NamesSavedStateAndTag(t *testing.T) {
	saved := 7
	rolledFrom := 3
	entry := recordv0.Entry{
		Type: recordv0.EntryTypeDeployment,
		Deployment: &recordv0.Deployment{
			Number: 4, Cause: recordv0.DeploymentCauseRollback,
			SavedStateNumber: &saved, RolledBackFrom: &rolledFrom,
		},
	}
	if got, want := journalSummary(entry, player.View{}), "Deployment #4 · Saved state #7 · Rollback of #3"; got != want {
		t.Fatalf("deployment summary = %q, want %q", got, want)
	}
	entry = historyEntry(9, time.Now())
	view := player.View{Tags: map[uuid.UUID]apiv0.TagResponse{historyTag: {Name: "speed"}}}
	if got, want := journalSummary(entry, view), "speed = 9 · good"; got != want {
		t.Fatalf("tag summary = %q, want %q", got, want)
	}
}

func TestParseScrub_ReadsTheRangeString(t *testing.T) {
	for text, want := range map[string]int{"0": 0, "500": 500, "1000": 1000, "": 0, "bad": 0, "-1": 0, "2000": timelineSteps} {
		if got := parseScrub(text); got != want {
			t.Errorf("parseScrub(%q) = %d, want %d", text, got, want)
		}
	}
}

func TestEntryAtOrBefore_SnapsByWallClock(t *testing.T) {
	h := &History{entries: []recordv0.Entry{
		historyEntry(2, time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)),
		historyEntry(5, time.Date(2026, 11, 25, 10, 2, 0, 0, time.UTC)),
	}}
	if got := h.entryAtOrBefore(time.Date(2026, 11, 25, 9, 59, 0, 0, time.UTC)); got != 0 {
		t.Errorf("before the window = %d, want 0", got)
	}
	if got := h.entryAtOrBefore(time.Date(2026, 11, 25, 10, 1, 0, 0, time.UTC)); got != 2 {
		t.Errorf("between entries = %d, want 2", got)
	}
	if got := h.entryAtOrBefore(time.Date(2026, 11, 25, 10, 3, 0, 0, time.UTC)); got != 5 {
		t.Errorf("after the window = %d, want 5", got)
	}
}

func TestHistory_ActionsUseSharedButtonMetric(t *testing.T) {
	entry := historyEntry(1, time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC))
	entry.Type = recordv0.EntryTypeDeployment
	entry.TagState = nil
	entry.Deployment = &recordv0.Deployment{Number: 1, Cause: recordv0.DeploymentCauseDeploy}
	h := &History{entries: []recordv0.Entry{entry}, cursor: 1, live: 1, scrub: -1}

	for name, html := range map[string]string{
		"journal row":       app.HTMLString(h.renderJournalRows(player.View{})[0]),
		"deployment marker": app.HTMLString(h.renderTimeline()),
	} {
		for _, want := range []string{"data-gs-button", "min-height:30px", "font-size:12px"} {
			if !strings.Contains(html, want) {
				t.Errorf("%s lacks %q: %s", name, want, html)
			}
		}
	}
}
