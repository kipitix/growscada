package operation

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	recordv0 "github.com/kipitix/growscada/contract/record/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

func TestOperation_UserNameHintAppearsWithoutAName(t *testing.T) {
	o := NewOperation(apiclient.New("http://localhost:9090", nil))
	html := app.HTMLString(o.renderUserNameHint())
	if !strings.Contains(html, `data-operation-user-name-hint`) || !strings.Contains(html, "Misc · User name") {
		t.Errorf("hint: %s", html)
	}
	o.author = "Ada"
	if html := app.HTMLString(o.renderUserNameHint()); strings.Contains(html, `data-operation-user-name-hint`) {
		t.Errorf("hint still shown with a name: %s", html)
	}
}

func TestOperation_PresenceOverlaysBadgesAndEvents(t *testing.T) {
	o := NewOperation(apiclient.New("http://localhost:9090", nil))
	sceneID, widgetID := uuid.New(), uuid.New()
	o.ownSessionID = "s1"
	o.presenceSessions = map[string]apiv0.PresenceSession{
		"s1": {SessionID: "s1", Author: "Ada", SceneID: sceneID, Hover: &apiv0.PresenceTarget{WidgetID: &widgetID}, Selection: &apiv0.PresenceTarget{WidgetID: &widgetID}},
		"s2": {SessionID: "s2", Author: "Ada", SceneID: sceneID},
		"s3": {SessionID: "s3", Author: "Bob", SceneID: sceneID, Hover: &apiv0.PresenceTarget{}},
	}
	authors := o.scenePresenceAuthors(sceneID)
	if got := uiutil.PresenceSummary(authors); got != "Ada ×2, Bob" {
		t.Errorf("scene badge = %q", got)
	}
	overlays, sceneHover := o.overlaysFor(sceneID)
	h := overlays[widgetID]
	if uiutil.PresenceSummary(h.Hovers) != "Ada" || uiutil.PresenceSummary(h.Selections) != "Ada" {
		t.Errorf("widget overlay = %+v", h)
	}
	if uiutil.PresenceSummary(sceneHover) != "Bob" {
		t.Errorf("scene hover = %+v", sceneHover)
	}
	// An activity event updates the session's picture (hover leaves).
	o.applyLiveActivity("s1", recordv0.Activity{
		Seq: 1, Actor: "Ada", Action: recordv0.ActivityActionHoverLeave, SceneID: sceneID, WidgetID: &widgetID,
	})
	overlays, _ = o.overlaysFor(sceneID)
	if len(overlays[widgetID].Hovers) != 0 {
		t.Errorf("hover leave did not clear the hover: %+v", overlays[widgetID].Hovers)
	}
	// A session_end removes the session.
	o.presenceSessions["s2"] = apiv0.PresenceSession{SessionID: "s2", Author: "Ada", SceneID: sceneID}
	o.ownSessionID = "s3" // keep session event not matched; directly delete as session_end would
	delete(o.presenceSessions, "s2")
	if got := uiutil.PresenceSummary(o.scenePresenceAuthors(sceneID)); got != "Ada, Bob" {
		t.Errorf("scene badge after end = %q", got)
	}
}
