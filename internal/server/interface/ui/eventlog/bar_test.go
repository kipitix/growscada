package eventlog

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
)

// TestShouldNotifyError guards the fix for the CODE_REVIEW.md finding that
// EventSource errors were entirely invisible (dead onError field, never
// assigned). The native EventSource retries automatically and re-fires its
// error event on every failed attempt, so only the transition into
// "degraded" should notify — not every retry during a prolonged outage.
func TestShouldNotifyError(t *testing.T) {
	notify, degraded := shouldNotifyError(false)
	if !notify || !degraded {
		t.Errorf("first error should notify and mark degraded, got notify=%v degraded=%v", notify, degraded)
	}

	notify, degraded = shouldNotifyError(true)
	if notify || !degraded {
		t.Errorf("repeated error while already degraded should not notify again, got notify=%v degraded=%v", notify, degraded)
	}
}

// TestResyncsOnOpen: a connection that took over from one still carrying
// the server's events fires no EventResync (nothing of the server's was
// missed), only the resync of its project.
func TestResyncsOnOpen(t *testing.T) {
	both := []string{EventResync, EventProjectResync}
	for _, tt := range []struct {
		name       string
		resyncs    []string
		skipServer bool
		want       []string
	}{
		{"first open", both, false, both},
		{"switch while connected", both, true, []string{EventProjectResync}},
		{"switch to no project while connected", []string{EventResync}, true, []string{}},
		{"no project, first open", []string{EventResync}, false, []string{EventResync}},
	} {
		got := resyncsOnOpen(tt.resyncs, tt.skipServer)
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
	if !slices.Equal(both, []string{EventResync, EventProjectResync}) {
		t.Errorf("the connection's resyncs were changed: %v", both)
	}
}

// TestForwards: a connection superseded by that of another project delivers
// the server's events until it is closed, never its old project's content.
func TestForwards(t *testing.T) {
	for _, et := range apiv0.EventTypes() {
		ev := apiv0.Event{Type: et}
		if !forwards(false, ev) {
			t.Errorf("%s from the current connection: not delivered", et)
		}
		content := strings.HasPrefix(et, "tag_") || strings.HasPrefix(et, "scene_") ||
			(strings.HasPrefix(et, "widget_") && !strings.HasPrefix(et, "widget_type_")) ||
			strings.HasPrefix(et, "library_import_") || strings.HasPrefix(et, "device_") ||
			strings.HasPrefix(et, "environment_") || et == apiv0.EventDeploymentCreated ||
			et == apiv0.EventSavedStateCreated || et == apiv0.EventSavedStateTitleUpdated
		if got := forwards(true, ev); got == content {
			t.Errorf("%s from a superseded connection: delivered %t, want %t", et, got, !content)
		}
	}
}

// TestForProject: an event is for a component showing a project unless it is
// tagged with another one; the server's events are untagged.
func TestForProject(t *testing.T) {
	shown, other := uuid.New(), uuid.New()
	tagged := func(id uuid.UUID) app.Action {
		return app.Action{Tags: app.Tags{ProjectTag: id.String()}}
	}
	for _, tt := range []struct {
		name string
		a    app.Action
		want bool
	}{
		{"the server's", app.Action{}, true},
		{"of the project shown", tagged(shown), true},
		{"of another project", tagged(other), false},
	} {
		if got := ForProject(tt.a, shown); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestRenderEntry_OneLineNeverOverlaps: the text of an entry is cut with an
// ellipsis, never wrapped: the row is exactly 22 px tall, so a message longer
// than a phone's width cannot grow over the row below (task 101).
func TestRenderEntry_OneLineNeverOverlaps(t *testing.T) {
	b := &Bar{}
	html := app.HTMLString(b.renderEntry(logEntry{
		Time:     "12:00:00",
		Category: allCategories[0],
		Text:     strings.Repeat("a long message of the server ", 20),
	}))
	for _, want := range []string{
		"height:22px",
		"overflow:hidden",
		"text-overflow:ellipsis",
		"white-space:nowrap",
		"min-width:0",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the entry lacks %q: %s", want, html)
		}
	}
}

// TestRenderFilters_WrapOnAPhone: the category pills wrap instead of running
// under the panel's edge on a narrow screen (task 101).
func TestRenderFilters_WrapOnAPhone(t *testing.T) {
	b := &Bar{filters: map[category]bool{}}
	if html := app.HTMLString(b.renderFilters()); !strings.Contains(html, "flex-wrap:wrap") {
		t.Errorf("the filters do not wrap: %s", html)
	}
}
