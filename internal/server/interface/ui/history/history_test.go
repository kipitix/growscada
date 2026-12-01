package history

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	recordv0 "github.com/kipitix/growscada/contract/record/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/player"
	"github.com/kipitix/growscada/internal/server/interface/ui/uitest"
	"github.com/kipitix/growscada/internal/server/servertest"
)

var postgres servertest.Postgres

func TestMain(m *testing.M) {
	code := m.Run()
	postgres.Close()
	os.Exit(code)
}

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

func (s *historySource) ReplayTo(until int64, follow bool) { s.until, s.follow = until, follow }
func (s *historySource) Follow(follow bool)                { s.follow = follow }
func (s *historySource) Close()                            { s.closed = true }

func (s *historySource) emit(entry recordv0.Entry) {
	if s.observe != nil {
		s.observe(entry)
	}
	if s.follow && s.events.Entry != nil {
		s.events.Entry(entry)
	}
}

func historyEntry(seq int64, at time.Time) recordv0.Entry {
	return recordv0.Entry{
		Header:    recordv0.Header{SchemaVersion: recordv0.SchemaVersion()},
		Seq:       seq,
		Timestamp: at.Format(time.RFC3339Nano),
		ProjectID: servertest.MainProject,
		Type:      recordv0.EntryTypeTagState,
		TagState:  &recordv0.TagState{TagID: historyTag, Value: strconv.FormatInt(seq, 10), Quality: "good"},
	}
}

var historyTag = uuid.NewSHA1(uuid.Nil, []byte("history-tag"))

type historyFixture struct {
	history *History
	source  *historySource
	engine  *uitest.Engine
	project *apiclient.ProjectClient
	tagID   uuid.UUID
	seqs    []int64
	scrolls []int64
}

// mountHistoryFixture arranges a deployed Tag on the real API, writes three
// values, and mounts History over that server. The Source is a test double only
// for live notifications; starting states and Journal pages are the server's.
func mountHistoryFixture(t *testing.T) *historyFixture {
	t.Helper()
	srv, _ := servertest.StartAPI(t, postgres.DB(t))
	api := apiclient.New(srv.URL, srv.Client())
	project := api.Project(servertest.MainProject)
	tag, err := project.CreateTag(context.Background(), apiv0.CreateTagRequest{Name: "speed", Type: "integer"})
	if err != nil {
		t.Fatalf("create tag: %v", err)
	}
	if _, err := project.CreateScene(context.Background(), apiv0.CreateSceneRequest{Name: "Overview", Width: 800, Height: 600}); err != nil {
		t.Fatalf("create scene: %v", err)
	}
	servertest.DeployProject(t, postgres.DB(t), servertest.MainProject)
	f := &historyFixture{project: project, tagID: tag.ID}
	f.write(t, "1")
	f.write(t, "2")
	f.write(t, "3")

	source := &historySource{}
	h := New(api)
	h.newSource = func(_ *apiclient.ProjectClient, observe func(recordv0.Entry), _ func(error)) replaySource {
		source.observe = observe
		return source
	}
	h.scrollJournalRow = func(position int64) { f.scrolls = append(f.scrolls, position) }
	h.SetProject(servertest.MainProject)
	engine := uitest.Load(t, mountHistory{h})
	engine.ConsumeAll()
	f.history, f.source, f.engine = h, source, engine
	return f
}

func (f *historyFixture) write(t *testing.T, value string) recordv0.Entry {
	t.Helper()
	written, err := f.project.SetTagValue(context.Background(), f.tagID, value, "good")
	if err != nil {
		t.Fatalf("set tag value: %v", err)
	}
	entries, err := f.project.Journal(context.Background(), written-1, 1)
	if err != nil {
		t.Fatalf("read written entry: %v", err)
	}
	if len(entries) != 1 || entries[0].Seq != written {
		t.Fatalf("written entries = %+v, want position %d", entries, written)
	}
	f.seqs = append(f.seqs, written)
	return entries[0]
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
	second, third := f.seqs[1], f.seqs[2]
	if !h.loaded || h.cursor != third || h.live != third || len(h.entries) != 4 {
		t.Fatalf("loaded=%v cursor=%d live=%d entries=%d err=%q toasts=%+v, want 3/3/3 and four entries", h.loaded, h.cursor, h.live, len(h.entries), h.loadErr, f.engine.TakeToasts())
	}
	if f.source.until != third || !f.source.follow {
		t.Fatalf("source target = %d follow=%v, want %d/true", f.source.until, f.source.follow, third)
	}

	f.run(func() { h.seekTo(second, true) })
	if h.cursor != second || h.live != third || f.source.until != second || f.source.follow {
		t.Fatalf("paused cursor=%d live=%d target=%d follow=%v, want %d/%d/%d/false", h.cursor, h.live, f.source.until, f.source.follow, second, third, second)
	}

	entry := f.write(t, "4")
	f.run(func() { f.source.emit(entry) })
	if h.cursor != second || h.live != entry.Seq {
		t.Fatalf("live tail moved paused cursor: cursor=%d live=%d", h.cursor, h.live)
	}

	f.run(func() { h.seekTo(entry.Seq, true) })
	if h.cursor != entry.Seq || h.player.Position() != entry.Seq || !f.source.follow {
		t.Fatalf("forward replay cursor=%d player=%d follow=%v, want %d/%d/true", h.cursor, h.player.Position(), f.source.follow, entry.Seq, entry.Seq)
	}

	live := f.write(t, "5")
	f.run(func() { f.source.emit(live) })
	if h.cursor != live.Seq || h.live != live.Seq || h.player.Position() != live.Seq {
		t.Fatalf("live follow cursor=%d live=%d player=%d, want %d/%d/%d", h.cursor, h.live, h.player.Position(), live.Seq, live.Seq, live.Seq)
	}

	f.run(func() { h.step(-1) })
	if h.cursor != entry.Seq || f.source.until != entry.Seq || f.source.follow {
		t.Fatalf("backward step cursor=%d target=%d follow=%v, want %d/%d/false", h.cursor, f.source.until, f.source.follow, entry.Seq, entry.Seq)
	}
}

// TestHistory_ScrollsTheJournalWithTheCursor: the first read, a live entry and
// a seek all scroll the Journal row of the cursor into view. go-app calls a
// component's OnUpdate only when an exported field changes, which the mode's
// own updates never do, so the redraw that paints the rows owns the scroll.
func TestHistory_ScrollsTheJournalWithTheCursor(t *testing.T) {
	f := mountHistoryFixture(t)
	h := f.history
	third := f.seqs[2]
	if len(f.scrolls) != 1 || f.scrolls[0] != third {
		t.Fatalf("the first window scrolled to %+v, want [%d]", f.scrolls, third)
	}

	live := f.write(t, "4")
	f.run(func() { f.source.emit(live) })
	if len(f.scrolls) != 2 || f.scrolls[1] != live.Seq {
		t.Fatalf("a live entry scrolled to %+v, want [%d %d]", f.scrolls, third, live.Seq)
	}

	second := f.seqs[1]
	f.run(func() { h.seekTo(second, true) })
	if len(f.scrolls) != 3 || f.scrolls[2] != second {
		t.Fatalf("a seek scrolled to %+v, want [%d %d %d]", f.scrolls, third, live.Seq, second)
	}

	f.run(func() { h.toggleJournal() })
	f.run(func() { h.seekTo(third, true) })
	if h.cursor != third {
		t.Fatalf("a seek with the pane collapsed moved the cursor to %d, want %d", h.cursor, third)
	}
	if len(f.scrolls) != 3 {
		t.Fatalf("a collapsed pane scrolled anyway: %+v", f.scrolls)
	}
}

// TestHistory_EntriesPlayback: one tick advances exactly one entry and stops at
// the live edge.
func TestHistory_EntriesPlayback(t *testing.T) {
	f := mountHistoryFixture(t)
	h := f.history
	first, second, third := f.seqs[0], f.seqs[1], f.seqs[2]
	f.run(func() { h.seekTo(first, true) })
	var scheduled []func()
	h.after = func(_ time.Duration, callback func()) { scheduled = append(scheduled, callback) }
	f.run(func() {
		h.setPlayMode(h.compoCtx, playEntries)
		h.togglePlayback()
	})
	if !h.playing || len(scheduled) != 1 {
		t.Fatalf("playing=%v scheduled=%d, want true/1", h.playing, len(scheduled))
	}
	f.engine.ConsumeAll()
	scheduled[0]()
	if h.cursor != second || !h.playing {
		t.Fatalf("first tick cursor=%d playing=%v, want %d/true", h.cursor, h.playing, second)
	}
	scheduled[1]()
	if h.cursor != third || !h.playing {
		t.Fatalf("second tick cursor=%d playing=%v, want %d/true", h.cursor, h.playing, third)
	}
	scheduled[2]()
	if h.cursor != third || h.playing {
		t.Fatalf("live edge cursor=%d playing=%v, want %d/false", h.cursor, h.playing, third)
	}
}

// TestHistory_TimePlayback: wall-clock playing at ×600 accumulates the
// elapsed time across ticks, so the second tick crosses the next ten-minute
// gap too and stops at the live edge. A target measured from the first tick
// alone would stall after the first one.
func TestHistory_TimePlayback(t *testing.T) {
	f := mountHistoryFixture(t)
	h := f.history
	start, second, third := h.entries[0].Seq, h.entries[2].Seq, h.entries[3].Seq
	base := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	for i := range h.entries {
		h.entries[i].Timestamp = base.Add(time.Duration(i) * 5 * time.Minute).Format(time.RFC3339Nano)
	}
	f.run(func() { h.seekTo(start, true) })
	now := h.positionTime(start)
	h.now = func() time.Time { return now }
	var scheduled []func()
	h.after = func(_ time.Duration, callback func()) { scheduled = append(scheduled, callback) }
	f.run(func() {
		h.speed = 600
		h.togglePlayback()
	})
	now = now.Add(time.Second)
	scheduled[0]()
	if h.cursor != second || !h.playing {
		t.Fatalf("first tick cursor=%d playing=%v, want %d/true", h.cursor, h.playing, second)
	}
	now = now.Add(time.Second)
	scheduled[1]()
	if h.cursor != third || h.playing {
		t.Fatalf("second tick cursor=%d playing=%v, want %d/false", h.cursor, h.playing, third)
	}
}

// TestScaleSpan_MomentScalesALongHistory: the right part of a scale longer than
// a season is still a moment inside the window instead of a wrapped one.
func TestScaleSpan_MomentScalesALongHistory(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s := scaleSpan{start: start, end: start.Add(200 * 24 * time.Hour)}
	if got := s.moment(0); !got.Equal(start) {
		t.Errorf("left edge = %s, want %s", got, start)
	}
	if got := s.moment(timelineSteps); !got.Equal(s.end) {
		t.Errorf("right edge = %s, want %s", got, s.end)
	}
	mid := s.moment(timelineSteps / 2)
	want := start.Add(100 * 24 * time.Hour)
	if diff := mid.Sub(want); diff < -time.Second || diff > time.Second {
		t.Errorf("middle = %s, want %s", mid, want)
	}
	nearEnd := s.moment(timelineSteps - 1)
	if nearEnd.Before(start) || s.end.Sub(nearEnd) > 6*time.Hour {
		t.Errorf("value %d = %s, want within six hours of %s", timelineSteps-1, nearEnd, s.end)
	}
}

// TestPositionTime_ScalesALongGap: interpolating between two entries a year and
// a long run of global positions apart stays inside the gap instead of wrapping.
func TestPositionTime_ScalesALongGap(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(365 * 24 * time.Hour)
	h := &History{entries: []recordv0.Entry{
		historyEntry(1, start),
		historyEntry(100001, end),
	}}
	mid := h.positionTime(50001)
	want := start.Add(182*24*time.Hour + 12*time.Hour)
	if diff := mid.Sub(want); diff < -time.Second || diff > time.Second {
		t.Errorf("position 50001 = %s, want %s", mid, want)
	}
	if mid.Before(start) || mid.After(end) {
		t.Errorf("position 50001 = %s, outside %s..%s", mid, start, end)
	}
}

func TestTruncateRunes_KeepsTheTextWhole(t *testing.T) {
	for _, value := range []string{
		strings.Repeat("я", 61),
		strings.Repeat("🙂", 61),
	} {
		got := truncateRunes(value, 60)
		if !utf8.ValidString(got) {
			t.Fatalf("truncated %q is not valid UTF-8: %q", value, got)
		}
		if runes := []rune(got); len(runes) != 60 {
			t.Errorf("truncated length = %d runes, want 60", len(runes))
		}
		if !strings.HasSuffix(got, "…") {
			t.Errorf("truncated %q does not end in an ellipsis", got)
		}
	}
	if got := truncateRunes("short", 60); got != "short" {
		t.Errorf("a short value changed to %q", got)
	}
}

func TestJournalSummary_TruncatesByRunes(t *testing.T) {
	entry := historyEntry(1, time.Now())
	entry.TagState.Value = strings.Repeat("я", 80)
	got := journalSummary(entry, player.View{})
	if !utf8.ValidString(got) {
		t.Fatalf("summary is not valid UTF-8: %q", got)
	}
	if !strings.Contains(got, "…") {
		t.Errorf("a long value is not shortened: %q", got)
	}
}

// TestHistoryKey_LeavesASelectAlone: a select keeps its arrows and Space,
// while a focused button hands Space back to the mode so playing still toggles
// after a click on a Journal row.

func TestHistory_ReadFailureIsNotANotDeployedProject(t *testing.T) {
	h := &History{loadErr: "read failed"}
	html := app.HTMLString(h.renderSceneArea(player.View{}))
	if strings.Contains(html, "Project is not deployed") {
		t.Errorf("a failed read rendered the not-deployed box: %s", html)
	}
}

func TestHistory_AReadErrorOutlivesALiveEntry(t *testing.T) {
	h := &History{mounted: true, projectID: servertest.MainProject,
		after: func(time.Duration, func()) {}}
	h.loadErr = "window read failed"
	h.recordEntry(historyEntry(1, time.Now()))
	if h.loadErr == "" {
		t.Error("a live entry cleared a failed window read's notice")
	}
	if !h.loaded {
		t.Error("an observed entry left the Journal window marked unloaded")
	}
	h.loadErr, h.loadErrSource = "tail read failed", true
	h.recordEntry(historyEntry(2, time.Now()))
	if h.loadErr != "" {
		t.Errorf("the tail's recovery left its notice %q", h.loadErr)
	}
}

func TestHistory_RetryKeepsTheCursor(t *testing.T) {
	f := mountHistoryFixture(t)
	h := f.history
	second := f.seqs[1]
	f.run(func() { h.seekTo(second, true) })
	f.source.until, f.source.follow = 0, true
	f.run(func() { h.retry() })
	if h.cursor != second || f.source.until != second || f.source.follow {
		t.Fatalf("retry cursor=%d target=%d follow=%v, want %d/%d/false",
			h.cursor, f.source.until, f.source.follow, second, second)
	}
}

func TestHistory_HomeGoesToTheFirstEntry(t *testing.T) {
	f := mountHistoryFixture(t)
	h := f.history
	first := h.entries[0].Seq
	f.run(func() { h.seekTo(f.seqs[2], true) })
	f.run(func() { h.home() })
	if h.cursor != first {
		t.Fatalf("Home cursor=%d, want %d", h.cursor, first)
	}
	if h.hasPrevious() {
		t.Error("Home left a previous entry to step to")
	}
}

func TestHistory_SetProjectResetsTheScaleState(t *testing.T) {
	h := &History{projectID: uuid.New(), zoom: time.Hour, scrubbing: true, scrubValue: 42}
	h.SetProject(uuid.Nil)
	if h.zoom != 0 || h.scrubbing || h.scrubValue != 0 {
		t.Fatalf("scale state after a Project switch: zoom=%s scrubbing=%v scrub=%d",
			h.zoom, h.scrubbing, h.scrubValue)
	}
}

func TestHistory_HasPreviousOffersOlderPages(t *testing.T) {
	h := &History{entries: []recordv0.Entry{{Seq: 5}}, cursor: 5}
	if !h.hasPrevious() {
		t.Error("a window that does not start at zero offered no previous entry")
	}
	h.allLoaded = true
	if h.hasPrevious() {
		t.Error("a whole history offered a previous entry at its first one")
	}
}

func TestHistory_RedrawsOnceForABurst(t *testing.T) {
	h := &History{mounted: true, projectID: servertest.MainProject}
	var scheduled []func()
	h.after = func(_ time.Duration, callback func()) { scheduled = append(scheduled, callback) }
	h.recordEntry(historyEntry(1, time.Now()))
	h.recordEntry(historyEntry(2, time.Now()))
	if len(scheduled) != 1 {
		t.Fatalf("a burst scheduled %d redraws, want 1", len(scheduled))
	}
	if len(h.entries) != 2 || h.entries[0].Seq != 1 || h.entries[1].Seq != 2 {
		t.Fatalf("entries = %+v, want two in order", h.entries)
	}
}

// TestHistory_PastPositionShowsTheDeploymentOfThatTime: seeking before a second
// Deploy shows the Scenes of the Deployment that ran then, and the present shows
// the running one again.
func TestHistory_PastPositionShowsTheDeploymentOfThatTime(t *testing.T) {
	f := mountHistoryFixture(t)
	h := f.history
	before := f.seqs[1]
	if _, err := f.project.CreateScene(context.Background(), apiv0.CreateSceneRequest{Name: "Workshop", Width: 800, Height: 600}); err != nil {
		t.Fatalf("create scene: %v", err)
	}
	servertest.DeployProject(t, postgres.DB(t), servertest.MainProject)

	f.run(func() { h.seekTo(before, true) })
	view := h.player.View()
	if view.Deployment == nil || view.Deployment.Number != 1 {
		t.Fatalf("past deployment = %+v, want #1", view.Deployment)
	}
	for _, scene := range view.Scenes {
		if scene.Name == "Workshop" {
			t.Fatalf("the past picture shows a Scene of the running Deployment: %+v", view.Scenes)
		}
	}

	f.run(func() { h.openCurrent() })
	view = h.player.View()
	if view.Deployment == nil || view.Deployment.Number != 2 {
		t.Fatalf("present deployment = %+v, want #2", view.Deployment)
	}
	found := false
	for _, scene := range view.Scenes {
		if scene.Name == "Workshop" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the present picture lacks the new Scene: %+v", view.Scenes)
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
	if got, want := journalSummary(entry, player.View{}), "Deployment #4 · Rolled back from #3 · Saved state #7"; got != want {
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

func TestHistory_JournalViewStateIsNotPersisted(t *testing.T) {
	f := mountHistoryFixture(t)
	h := f.history
	_ = h.compoCtx.LocalStorage().Set("history:journalWidth", 999)
	_ = h.compoCtx.LocalStorage().Set("history:journalCollapsed", true)
	h.OnDismount()
	h.journalWidth, h.journalCollapsed = defaultJournalWidth, false
	h.OnMount(h.compoCtx)
	f.engine.ConsumeAll()
	if h.journalWidth != defaultJournalWidth || h.journalCollapsed {
		t.Fatalf("Journal view state was restored: width=%d collapsed=%v", h.journalWidth, h.journalCollapsed)
	}
}

func TestHistory_ZoomWheel(t *testing.T) {
	start := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	h := &History{entries: []recordv0.Entry{
		historyEntry(1, start),
		historyEntry(2, start.Add(time.Hour)),
	}, live: 2}
	h.setZoom(10 * time.Minute)
	h.zoomWheel(-1)
	if h.zoom != 5*time.Minute {
		t.Fatalf("wheel up zoom = %v, want 5m", h.zoom)
	}
	h.zoomWheel(1)
	if h.zoom != 10*time.Minute {
		t.Fatalf("wheel down zoom = %v, want 10m", h.zoom)
	}
	h.zoomWheel(0)
	if h.zoom != 10*time.Minute {
		t.Fatalf("horizontal wheel changed zoom to %v", h.zoom)
	}
}

func TestHistory_ZoomAllLoadsWholeHistory(t *testing.T) {
	f := mountHistoryFixture(t)
	h := f.history
	h.allLoaded = false
	h.zoom = time.Minute
	f.run(func() { h.zoomAll() })
	if h.zoom != 0 || !h.allLoaded || h.loadingAll || h.zoomLabel() != "All history" {
		t.Fatalf("zoom all: zoom=%v allLoaded=%v loading=%v label=%q", h.zoom, h.allLoaded, h.loadingAll, h.zoomLabel())
	}
	entries, err := f.project.Journal(context.Background(), 0, 1000)
	if err != nil {
		t.Fatalf("read whole journal: %v", err)
	}
	if len(entries) != len(h.entries) {
		t.Fatalf("loaded %d entries, want all %d", len(h.entries), len(entries))
	}
}

func TestHistory_DeploymentMarkerPosition(t *testing.T) {
	start := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	entry := func(seq int64, at time.Time) recordv0.Entry {
		entry := historyEntry(seq, at)
		entry.Type = recordv0.EntryTypeDeployment
		entry.TagState = nil
		entry.Deployment = &recordv0.Deployment{Number: int(seq), Cause: recordv0.DeploymentCauseDeploy}
		return entry
	}
	h := &History{
		entries: []recordv0.Entry{
			entry(1, start),
			entry(2, start.Add(30*time.Minute)),
			entry(3, start.Add(time.Hour)),
		},
		cursor: 3, live: 3,
	}
	html := app.HTMLString(h.renderTimeline())
	for _, want := range []string{"left:0.00%", "left:50.00%", "left:100.00%"} {
		if !strings.Contains(html, want) {
			t.Errorf("timeline lacks marker position %q: %s", want, html)
		}
	}
	if strings.Contains(html, "left:50000.00%") {
		t.Errorf("timeline keeps the 0-1000 ratio as a percentage: %s", html)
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

func TestHistory_JournalRowsSeparatePlayedFromUnplayed(t *testing.T) {
	start := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	h := &History{entries: []recordv0.Entry{
		historyEntry(1, start),
		historyEntry(2, start.Add(time.Second)),
		historyEntry(3, start.Add(2*time.Second)),
	}, cursor: 2, live: 3}

	rows := h.renderJournalRows(player.View{})
	if len(rows) != 3 {
		t.Fatalf("rendered %d rows, want 3", len(rows))
	}
	for i, wantPlayed := range []bool{true, true, false} {
		html := app.HTMLString(rows[i])
		// go-app writes a true boolean attribute bare and a false one with its
		// value, so a row is unplayed exactly when the attribute says "false".
		gotPlayed := !strings.Contains(html, `data-journal-played="false"`)
		if gotPlayed != wantPlayed {
			t.Errorf("row %d played = %t, want %t: %s", i, gotPlayed, wantPlayed, html)
		}
		wantOpacity := "opacity:" + journalRowOpacity(wantPlayed)
		if !strings.Contains(html, wantOpacity) {
			t.Errorf("row %d lacks %q: %s", i, wantOpacity, html)
		}
	}
}

func TestHistory_JournalRowsShowTypeIcons(t *testing.T) {
	start := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	deployment := historyEntry(1, start)
	deployment.Type = recordv0.EntryTypeDeployment
	deployment.TagState = nil
	deployment.Deployment = &recordv0.Deployment{Number: 1, Cause: recordv0.DeploymentCauseDeploy}
	h := &History{entries: []recordv0.Entry{deployment, historyEntry(2, start.Add(time.Second))},
		cursor: 2, live: 2}

	rows := h.renderJournalRows(player.View{})
	for i, want := range []struct{ kind, icon string }{
		{"deployment", "deploy"},
		{"tag_state", "tag-state"},
	} {
		html := app.HTMLString(rows[i])
		for _, attr := range []string{
			fmt.Sprintf(`data-journal-type="%s"`, want.kind),
			fmt.Sprintf(`data-icon="%s"`, want.icon),
			`role="img"`,
			fmt.Sprintf(`aria-label="%s"`, want.kind),
			fmt.Sprintf(`title="%s"`, want.kind),
		} {
			if !strings.Contains(html, attr) {
				t.Errorf("row %d lacks %q: %s", i, attr, html)
			}
		}
	}
}

// TestHistory_JournalPaneCanShrinkToItsWidth guards the pane's width: a row's
// summary is nowrap, so without a zero minimum the widest summary widened the
// pane and pushed the whole screen past the viewport at the start of playback.
func TestHistory_JournalPaneCanShrinkToItsWidth(t *testing.T) {
	h := &History{entries: []recordv0.Entry{historyEntry(12, time.Date(2026, 11, 25, 6, 1, 31, 0, time.UTC))},
		cursor: 12, live: 12}
	html := app.HTMLString(h.renderJournal(player.View{}))
	for _, want := range []string{`data-history-journal-list`, "min-width:0", "overflow-x:hidden"} {
		if !strings.Contains(html, want) {
			t.Errorf("Journal pane lacks %q: %s", want, html)
		}
	}
}

func TestHistory_ControlsUseIcons(t *testing.T) {
	h := &History{playMode: playTime, speed: 1,
		entries: []recordv0.Entry{historyEntry(1, time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC))},
		cursor:  1, live: 1}
	for name, html := range map[string]string{
		"controls": app.HTMLString(h.renderControls()),
		"zoom":     app.HTMLString(h.renderZoomControls()),
	} {
		for _, icon := range map[string][]string{
			"controls": {"play", "home", "live"},
			"zoom":     {"fit-all"},
		}[name] {
			if !strings.Contains(html, fmt.Sprintf(`data-icon="%s"`, icon)) {
				t.Errorf("%s lack the %q icon: %s", name, icon, html)
			}
		}
		for _, want := range []string{"data-gs-icon", "aria-label"} {
			if !strings.Contains(html, want) {
				t.Errorf("%s lacks %q: %s", name, want, html)
			}
		}
	}
}

// TestHistory_CompactJournalShrinksToTheWorkspace guards a short screen: the
// Journal took a fixed minimum of the workspace and spilled over the time
// scale, which the layout then painted over its rows.
func TestHistory_CompactJournalShrinksToTheWorkspace(t *testing.T) {
	h := &History{compact: true,
		entries: []recordv0.Entry{historyEntry(1, time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC))},
		cursor:  1, live: 1}
	html := app.HTMLString(h.renderJournal(player.View{}))
	for _, want := range []string{"height:40%", "flex-shrink:1", "min-height:0"} {
		if !strings.Contains(html, want) {
			t.Errorf("compact Journal lacks %q: %s", want, html)
		}
	}
}

// TestHistory_TimelineTicksStayInsideTheScale guards the foot of the scale: its
// labels once hung below the pane, over what stands under it, and the first and
// the last stuck out sideways.
func TestHistory_TimelineTicksStayInsideTheScale(t *testing.T) {
	start := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	h := &History{entries: []recordv0.Entry{
		historyEntry(1, start),
		historyEntry(2, start.Add(time.Hour)),
	}, cursor: 2, live: 2}
	html := app.HTMLString(h.renderTimeline())
	if got, want := strings.Count(html, "translateX(-50%)"), 3; got != want {
		t.Errorf("centred ticks = %d, want %d of five: %s", got, want, html)
	}
	for _, want := range []string{"height:12px", "line-height:1"} {
		if !strings.Contains(html, want) {
			t.Errorf("timeline ticks lack %q: %s", want, html)
		}
	}
}

func TestHistory_JournalFilterNarrowsTheRows(t *testing.T) {
	start := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	deployment := historyEntry(1, start)
	deployment.Type = recordv0.EntryTypeDeployment
	deployment.TagState = nil
	deployment.Deployment = &recordv0.Deployment{Number: 1, Cause: recordv0.DeploymentCauseDeploy}
	view := player.View{Tags: map[uuid.UUID]apiv0.TagResponse{historyTag: {Name: "speed"}}}
	h := &History{entries: []recordv0.Entry{
		deployment,
		historyEntry(2, start.Add(time.Second)),
		historyEntry(3, start.Add(2*time.Second)),
	}, cursor: 3, live: 3}

	h.journalFilterKind = recordv0.EntryTypeDeployment
	rows := h.renderJournalRows(view)
	if len(rows) != 1 || !strings.Contains(app.HTMLString(rows[0]), `data-journal-position="1"`) {
		t.Fatalf("kind filter kept %d rows, want the deployment alone", len(rows))
	}

	h.journalFilterKind = ""
	h.journalFilterText = "SPEED = 2"
	rows = h.renderJournalRows(view)
	if len(rows) != 1 || !strings.Contains(app.HTMLString(rows[0]), `data-journal-position="2"`) {
		t.Fatalf("text filter kept %d rows, want entry #2 alone", len(rows))
	}

	h.journalFilterText = "nothing like this"
	rows = h.renderJournalRows(view)
	if len(rows) != 1 || !strings.Contains(app.HTMLString(rows[0]), "No Journal entries match the filter.") {
		t.Fatalf("empty filter answered %d rows", len(rows))
	}
}

func TestHistory_JournalFilterControls(t *testing.T) {
	h := &History{journalFilterOpen: true,
		entries: []recordv0.Entry{historyEntry(1, time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC))},
		cursor:  1, live: 1}
	html := app.HTMLString(h.renderJournal(player.View{}))
	for _, want := range []string{
		`data-history-journal-filter-toggle`,
		`data-history-journal-filter `,
		`data-history-journal-filter-kind`,
		`data-history-journal-filter-text`,
		`data-history-journal-filter-clear`,
		"All kinds",
		"Deployments",
		"Tag states",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("Journal filter lacks %q: %s", want, html)
		}
	}
}

func TestHistory_JournalFilterOffersTheWholeHistory(t *testing.T) {
	h := &History{entries: []recordv0.Entry{historyEntry(1, time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC))},
		cursor: 1, live: 1, journalFilterKind: recordv0.EntryTypeDeployment}
	html := app.HTMLString(h.renderJournal(player.View{}))
	if !strings.Contains(html, "Search all history") {
		t.Errorf("a filter with no match in the window offers no whole history: %s", html)
	}
	h.allLoaded = true
	html = app.HTMLString(h.renderJournal(player.View{}))
	if strings.Contains(html, "Search all history") {
		t.Errorf("a filter over the whole history still offers to load it: %s", html)
	}
}

func TestHistory_ActionsUseSharedButtonMetric(t *testing.T) {
	entry := historyEntry(1, time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC))
	entry.Type = recordv0.EntryTypeDeployment
	entry.TagState = nil
	entry.Deployment = &recordv0.Deployment{Number: 1, Cause: recordv0.DeploymentCauseDeploy}
	h := &History{entries: []recordv0.Entry{entry}, cursor: 1, live: 1}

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
