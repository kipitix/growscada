package player

import (
	"testing"
	"time"

	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	projectv0 "github.com/kipitix/growscada/contract/project/v0"
)

// recordingSource records what the Player asks of it and lets a test report
// what the stream does.
type recordingSource struct {
	opens  []int64
	events Events
	closes int
}

func (s *recordingSource) Open(_ app.Context, from int64, events Events) {
	s.opens = append(s.opens, from)
	s.events = events
}

func (s *recordingSource) Close() { s.closes++ }

// newTestPlayer is a Player with no component behind it: the Source is
// recorded and the timers are captured instead of run.
func newTestPlayer(source Source) (*Player, *[]func()) {
	var scheduled []func()
	p := &Player{
		source:     source,
		streamFrom: -1,
		retryDelay: initialRetryDelay,
	}
	p.after = func(_ time.Duration, f func()) { scheduled = append(scheduled, f) }
	p.updater = updateBatcher{
		interval: redrawInterval,
		after:    func(d time.Duration, f func()) { p.after(d, f) },
		request:  func() {},
	}
	return p, &scheduled
}

// TestPlayer_ReopensWhenTheStartingStateMoved: a stream opened from an older
// position than the starting state the Player now holds is reopened from the
// newer one, so the entries between the two are not replayed.
func TestPlayer_ReopensWhenTheStartingStateMoved(t *testing.T) {
	source := &recordingSource{}
	p, _ := newTestPlayer(source)
	p.open()
	if len(source.opens) != 1 || source.opens[0] != 0 {
		t.Fatalf("opens = %v, want one from 0", source.opens)
	}

	p.model.MergeSnapshot(apiv0.OperationStateResponse{Position: 7})
	source.events.Opened()
	if len(source.opens) != 2 || source.opens[1] != 7 {
		t.Fatalf("opens = %v, want the stream reopened from 7", source.opens)
	}

	source.events.Opened()
	if len(source.opens) != 2 {
		t.Errorf("an open at the current position reopened the stream: %v", source.opens)
	}
	if !p.Connected() {
		t.Error("the open stream did not mark the Player connected")
	}
}

// TestPlayer_AliveAfterAFailedRead: the stream never dropped, so a table read
// that answers again only marks the Player connected, without a resync.
func TestPlayer_AliveAfterAFailedRead(t *testing.T) {
	source := &recordingSource{}
	p, _ := newTestPlayer(source)
	p.open()

	source.events.Lost(false)
	if p.Connected() {
		t.Fatal("a failed read left the Player connected")
	}
	source.events.Alive()
	if !p.Connected() {
		t.Error("a read that answered again did not mark the Player connected")
	}
}

// TestPlayer_LostConnection: a stream the browser retries only marks the
// Player disconnected; one it gave up on also schedules a full resync.
func TestPlayer_LostConnection(t *testing.T) {
	source := &recordingSource{}
	p, scheduled := newTestPlayer(source)
	p.open()

	source.events.Lost(false)
	if p.Connected() {
		t.Error("a lost stream left the Player connected")
	}
	if p.retryScheduled {
		t.Error("a native retry scheduled a resync")
	}

	source.events.Lost(true)
	if !p.retryScheduled {
		t.Error("a stream the browser gave up on scheduled no resync")
	}
	scheduledRetry := len(*scheduled)
	source.events.Lost(true)
	if len(*scheduled) != scheduledRetry {
		t.Errorf("repeated losses scheduled %d callbacks, want %d", len(*scheduled), scheduledRetry)
	}
}

// TestPlayer_ExhaustedLossUsesOwnerReconnect: Operation keeps the default
// current-state resync, while History can reconnect at its own cursor.
func TestPlayer_ExhaustedLossUsesOwnerReconnect(t *testing.T) {
	source := &recordingSource{}
	p, scheduled := newTestPlayer(source)
	reconnected := 0
	p.WithReconnect(func() { reconnected++ })
	p.open()

	source.events.Lost(true)
	if len(*scheduled) != 1 {
		t.Fatalf("scheduled callbacks = %d, want one reconnect", len(*scheduled))
	}
	(*scheduled)[0]()
	if reconnected != 1 {
		t.Fatalf("owner reconnect called %d times, want 1", reconnected)
	}
}

// TestPlayer_CarriesTheRetryDelayAndResetsItOnOpen: a Player created after a
// loss can continue the owner's backoff, and an open resets it for the next
// outage.
func TestPlayer_CarriesTheRetryDelayAndResetsItOnOpen(t *testing.T) {
	source := &recordingSource{}
	p, _ := newTestPlayer(source)
	p.WithRetryDelay(8 * time.Second)
	p.Start(apiv0.OperationStateResponse{})
	if got := p.RetryDelay(); got != 8*time.Second {
		t.Fatalf("seeded retry delay = %s, want 8s", got)
	}
	source.events.Opened()
	if got := p.RetryDelay(); got != initialRetryDelay {
		t.Fatalf("retry delay after an open = %s, want %s", got, initialRetryDelay)
	}
}

// TestPlayer_ApplyReplay: a replay entry moves the same model a Source entry
// does, and an older entry cannot roll the picture back.
func TestPlayer_ApplyReplay(t *testing.T) {
	tagID := id("speed")
	p, _ := newTestPlayer(&recordingSource{})
	p.model.SetDeployment(deployment(1, []projectv0.TagDefinition{{ID: tagID, Name: "speed", Type: "integer"}}, nil, nil))

	p.Apply(tagEntry(5, tagID, "42", "good"))
	if p.Position() != 5 {
		t.Fatalf("position = %d, want 5", p.Position())
	}
	if state, ok := p.model.TagState(tagID); !ok || state.Value != "42" || state.Seq != 5 {
		t.Fatalf("state = %+v, %v, want 42 at 5", state, ok)
	}

	p.Apply(tagEntry(4, tagID, "old", "bad"))
	if p.Position() != 5 {
		t.Errorf("an older entry moved the position back to %d", p.Position())
	}
	if state, _ := p.model.TagState(tagID); state.Value != "42" {
		t.Errorf("an older entry rolled the state back: %+v", state)
	}

	p.Close()
	p.Apply(tagEntry(6, tagID, "43", "good"))
	if p.Position() != 5 {
		t.Error("a closed Player applied a replay entry")
	}
}

// TestPlayer_DeploymentNeeded: a document read is needed while the Player runs
// no Deployment or one older than the document; a read a newer Deployment has
// overtaken is not, so its failure is not a lost connection.
func TestPlayer_DeploymentNeeded(t *testing.T) {
	p, _ := newTestPlayer(&recordingSource{})
	if !p.deploymentNeeded(1) {
		t.Error("a Player without a Deployment does not need its first document")
	}
	p.model.SetDeployment(deployment(2, nil, nil, nil))
	if p.deploymentNeeded(1) || p.deploymentNeeded(2) {
		t.Error("a Deployment the Player already runs is still needed")
	}
	if !p.deploymentNeeded(3) {
		t.Error("a Deployment newer than the one shown is not needed")
	}
}

// TestPlayer_Close: closing ends the source and ignores whatever a replaced
// stream still reports.
func TestPlayer_Close(t *testing.T) {
	source := &recordingSource{}
	p, _ := newTestPlayer(source)
	p.open()
	p.Close()

	if source.closes != 1 {
		t.Errorf("Close called the source %d times, want 1", source.closes)
	}
	// A callback of the closed stream is ignored.
	source.events.Lost(true)
	if p.retryScheduled {
		t.Error("a closed Player scheduled a resync")
	}
	p.Close()
	if source.closes != 1 {
		t.Errorf("the second Close called the source %d times, want 1", source.closes)
	}
}
