package player

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	recordv0 "github.com/kipitix/growscada/contract/record/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/uitest"
	"github.com/kipitix/growscada/internal/server/servertest"
)

var postgres servertest.Postgres

func TestMain(m *testing.M) {
	code := m.Run()
	postgres.Close()
	os.Exit(code)
}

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

type replayData struct {
	url           string
	project       *apiclient.ProjectClient
	tagID         uuid.UUID
	deploymentSeq int64
	seqs          []int64
}

// startReplayAPI arranges a deployed Tag on the real API. The returned positions
// are the server's own, so the test never assumes the global sequence starts at 1.
func startReplayAPI(t *testing.T, values ...string) replayData {
	t.Helper()
	srv, _ := servertest.StartAPI(t, postgres.DB(t))
	api := apiclient.New(srv.URL, srv.Client())
	project := api.Project(servertest.MainProject)
	tag, err := project.CreateTag(context.Background(), apiv0.CreateTagRequest{Name: "speed", Type: "integer"})
	if err != nil {
		t.Fatalf("create tag: %v", err)
	}
	servertest.DeployProject(t, postgres.DB(t), servertest.MainProject)
	entries, err := project.Journal(context.Background(), 0, 100)
	if err != nil {
		t.Fatalf("read deployment journal: %v", err)
	}
	data := replayData{url: srv.URL, project: project, tagID: tag.ID}
	for _, entry := range entries {
		if entry.Type == recordv0.EntryTypeDeployment {
			data.deploymentSeq = entry.Seq
			break
		}
	}
	if data.deploymentSeq == 0 {
		t.Fatal("the deployed Project has no deployment entry")
	}
	for _, value := range values {
		data.write(t, value)
	}
	return data
}

func (d *replayData) write(t *testing.T, value string) int64 {
	t.Helper()
	written, err := d.project.SetTagValue(context.Background(), d.tagID, value, "good")
	if err != nil {
		t.Fatalf("set tag value: %v", err)
	}
	d.seqs = append(d.seqs, written)
	return written
}

func replayFixture(t *testing.T, project *apiclient.ProjectClient, from, until int64, follow bool) (*ReplaySource, *replayLive, *[]int64, *[]int64, *uitest.Engine, *replayHost) {
	t.Helper()
	live := &replayLive{}
	var observed, played []int64
	source := NewReplaySource(project,
		func(entry recordv0.Entry) {
			if entry.Type == recordv0.EntryTypeTagState {
				observed = append(observed, entry.Seq)
			}
		},
		func(error) {})
	source.newLive = func(*apiclient.ProjectClient) Source { return live }
	source.ReplayTo(until, follow)
	host := &replayHost{
		source: source,
		from:   from,
		events: Events{Entry: func(entry recordv0.Entry) {
			if entry.Type == recordv0.EntryTypeTagState {
				played = append(played, entry.Seq)
			}
		}},
		openOnMount: true,
	}
	engine := uitest.Load(t, host)
	engine.ConsumeAll()
	return source, live, &observed, &played, engine, host
}

// TestReplaySource_ReplaysToCursorAndKeepsTailPaused: pages up to the cursor are
// applied in order; later entries extend the observed log without moving the
// Player until the cursor follows the live edge again.
func TestReplaySource_ReplaysToCursorAndKeepsTailPaused(t *testing.T) {
	data := startReplayAPI(t, "1", "2")
	first, second := data.seqs[0], data.seqs[1]
	source, live, observed, played, engine, host := replayFixture(t, data.project, data.deploymentSeq, second, false)
	third := data.write(t, "3")
	host.ctx.Dispatch(func(app.Context) { live.notify(third) })
	engine.ConsumeAll()

	if got := *observed; !equalSeq(got, []int64{first, second, third}) {
		t.Fatalf("observed = %v, want [%d %d %d]", got, first, second, third)
	}
	if got := *played; !equalSeq(got, []int64{first, second}) {
		t.Fatalf("played = %v, want [%d %d]", got, first, second)
	}
	if live.from != second {
		t.Errorf("live notifier starts at %d, want %d", live.from, second)
	}

	source.ReplayTo(third, true)
	host.ctx.Dispatch(func(app.Context) { source.Open(host.ctx, second, host.events) })
	engine.ConsumeAll()
	if got := *played; !equalSeq(got, []int64{first, second, third}) {
		t.Fatalf("followed played = %v, want [%d %d %d]", got, first, second, third)
	}
}

// TestReplaySource_LiveNotificationFillsSkippedPositions: History trusts the
// table, not the at-most-once stream payload. A notification for the newest
// position reads and delivers every Tag entry before it in order.
func TestReplaySource_LiveNotificationFillsSkippedPositions(t *testing.T) {
	data := startReplayAPI(t, "1", "2", "3")
	_, live, observed, played, engine, host := replayFixture(t, data.project, data.deploymentSeq, 0, true)
	host.ctx.Dispatch(func(app.Context) { live.notify(data.seqs[2]) })
	engine.ConsumeAll()
	if got := *observed; !equalSeq(got, data.seqs) {
		t.Fatalf("observed = %v, want %v", got, data.seqs)
	}
	if got := *played; !equalSeq(got, data.seqs) {
		t.Fatalf("played = %v, want %v", got, data.seqs)
	}
}

type blockingJournalTransport struct {
	base    http.RoundTripper
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (t *blockingJournalTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.HasSuffix(req.URL.Path, apiv0.JournalPath) {
		t.once.Do(func() { close(t.started) })
		<-t.release
	}
	return t.base.RoundTrip(req)
}

// TestReplaySource_CloseDropsAnInFlightRead: a replaced open cannot deliver an
// old page or open a stale notifier. The request itself goes to the real API;
// the transport only holds it long enough to replace the Source.
func TestReplaySource_CloseDropsAnInFlightRead(t *testing.T) {
	data := startReplayAPI(t, "1")
	transport := &blockingJournalTransport{
		base:    http.DefaultTransport,
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	client := apiclient.New(data.url, &http.Client{Transport: transport})
	live := &replayLive{}
	var observed, played []int64
	source := NewReplaySource(client.Project(servertest.MainProject),
		func(entry recordv0.Entry) {
			if entry.Type == recordv0.EntryTypeTagState {
				observed = append(observed, entry.Seq)
			}
		},
		func(error) {})
	source.newLive = func(*apiclient.ProjectClient) Source { return live }
	source.ReplayTo(data.seqs[0], false)
	host := &replayHost{
		source: source,
		events: Events{Entry: func(entry recordv0.Entry) {
			if entry.Type == recordv0.EntryTypeTagState {
				played = append(played, entry.Seq)
			}
		}},
	}
	engine := uitest.Load(t, host)
	host.ctx.Dispatch(func(app.Context) { source.Open(host.ctx, data.deploymentSeq, host.events) })
	engine.ConsumeNext()
	select {
	case <-transport.started:
	case <-time.After(5 * time.Second):
		t.Fatal("the Journal read did not start")
	}
	host.ctx.Dispatch(func(app.Context) { source.Close() })
	close(transport.release)
	engine.ConsumeAll()
	if len(observed) != 0 || len(played) != 0 {
		t.Fatalf("a closed replay delivered observed=%v played=%v", observed, played)
	}
	if live.from != 0 {
		t.Errorf("a stale read opened the notifier at %d", live.from)
	}
}

// failingJournalTransport fails the first n Journal reads and passes the rest
// to the real API.
type failingJournalTransport struct {
	base     http.RoundTripper
	failures int
}

func (t *failingJournalTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.failures > 0 && strings.HasSuffix(req.URL.Path, apiv0.JournalPath) {
		t.failures--
		return nil, errors.New("journal read failed")
	}
	return t.base.RoundTrip(req)
}

// TestReplaySource_ReplayFailureAsksForReconnect: a read that fails before the
// live notifier opens leaves nothing that would retry it, so the loss is
// reported as exhausted and the owner rereads its own cursor.
func TestReplaySource_ReplayFailureAsksForReconnect(t *testing.T) {
	data := startReplayAPI(t, "1")
	transport := &failingJournalTransport{base: http.DefaultTransport, failures: 1}
	client := apiclient.New(data.url, &http.Client{Transport: transport})
	live := &replayLive{}
	var losses []bool
	source := NewReplaySource(client.Project(servertest.MainProject), func(recordv0.Entry) {}, func(error) {})
	source.newLive = func(*apiclient.ProjectClient) Source { return live }
	source.ReplayTo(data.seqs[0], false)
	host := &replayHost{
		source:      source,
		from:        data.deploymentSeq,
		openOnMount: true,
		events: Events{
			Entry: func(recordv0.Entry) {},
			Lost:  func(exhausted bool) { losses = append(losses, exhausted) },
		},
	}
	engine := uitest.Load(t, host)
	engine.ConsumeAll()
	if len(losses) != 1 || !losses[0] {
		t.Fatalf("losses = %v, want one exhausted loss", losses)
	}
	if live.from != 0 {
		t.Errorf("a failed replay opened the notifier at %d", live.from)
	}
}

// TestReplaySource_LiveFailureHeals: a read that fails with the notifier open
// is retryable, and the next read that answers reports Alive instead of leaving
// the Player disconnected for good.
func TestReplaySource_LiveFailureHeals(t *testing.T) {
	data := startReplayAPI(t, "1")
	transport := &failingJournalTransport{base: http.DefaultTransport, failures: 1}
	client := apiclient.New(data.url, &http.Client{Transport: transport})
	live := &replayLive{}
	var observed, played []int64
	var losses []bool
	alive := 0
	source := NewReplaySource(client.Project(servertest.MainProject),
		func(entry recordv0.Entry) {
			if entry.Type == recordv0.EntryTypeTagState {
				observed = append(observed, entry.Seq)
			}
		},
		func(error) {})
	source.newLive = func(*apiclient.ProjectClient) Source { return live }
	source.after = func(time.Duration, func()) {}
	source.ReplayTo(data.deploymentSeq, true)
	host := &replayHost{
		source:      source,
		from:        data.deploymentSeq,
		openOnMount: true,
		events: Events{
			Entry: func(entry recordv0.Entry) {
				if entry.Type == recordv0.EntryTypeTagState {
					played = append(played, entry.Seq)
				}
			},
			Lost:  func(exhausted bool) { losses = append(losses, exhausted) },
			Alive: func() { alive++ },
		},
	}
	engine := uitest.Load(t, host)
	engine.ConsumeAll()

	host.ctx.Dispatch(func(app.Context) { live.notify(data.seqs[0]) })
	engine.ConsumeAll()
	if len(observed) != 0 {
		t.Fatalf("a failed read observed %v", observed)
	}
	if len(losses) != 1 || losses[0] {
		t.Fatalf("losses = %v, want one retryable loss", losses)
	}

	host.ctx.Dispatch(func(app.Context) { live.notify(data.seqs[0]) })
	engine.ConsumeAll()
	if alive == 0 {
		t.Error("a read that answered after a failure did not report alive")
	}
	if !equalSeq(observed, data.seqs) {
		t.Errorf("observed = %v, want %v", observed, data.seqs)
	}
	if !equalSeq(played, data.seqs) {
		t.Errorf("played = %v, want %v", played, data.seqs)
	}
}

// TestReplaySource_LiveFailureRetriesTheRead: with the notifier open a failed
// tail read is retried by the source itself, so a quiet Project heals without
// waiting for another entry.
func TestReplaySource_LiveFailureRetriesTheRead(t *testing.T) {
	data := startReplayAPI(t, "1")
	transport := &failingJournalTransport{base: http.DefaultTransport, failures: 1}
	client := apiclient.New(data.url, &http.Client{Transport: transport})
	live := &replayLive{}
	var observed []int64
	alive := 0
	source := NewReplaySource(client.Project(servertest.MainProject),
		func(entry recordv0.Entry) {
			if entry.Type == recordv0.EntryTypeTagState {
				observed = append(observed, entry.Seq)
			}
		},
		func(error) {})
	source.newLive = func(*apiclient.ProjectClient) Source { return live }
	var retry func()
	source.after = func(_ time.Duration, callback func()) { retry = callback }
	source.ReplayTo(data.deploymentSeq, true)
	host := &replayHost{
		source:      source,
		from:        data.deploymentSeq,
		openOnMount: true,
		events: Events{
			Entry: func(recordv0.Entry) {},
			Lost:  func(bool) {},
			Alive: func() { alive++ },
		},
	}
	engine := uitest.Load(t, host)
	engine.ConsumeAll()

	host.ctx.Dispatch(func(app.Context) { live.notify(data.seqs[0]) })
	engine.ConsumeAll()
	if retry == nil {
		t.Fatal("a failed tail read scheduled no retry")
	}
	if alive != 0 {
		t.Fatalf("alive before the retry: %d", alive)
	}

	retry()
	engine.ConsumeAll()
	if !equalSeq(observed, data.seqs) {
		t.Errorf("observed = %v, want %v", observed, data.seqs)
	}
	if alive == 0 {
		t.Error("the retried read did not report alive")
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
