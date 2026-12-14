package livescene

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

func TestView_DrawsPresenceHighlightsAndLabels(t *testing.T) {
	widgetID := uuid.New()
	sceneID := uuid.New()
	v := &View{
		Scene:           apiv0.SceneResponse{ID: sceneID, Name: "Main", Width: 200, Height: 100},
		Widgets:         []apiv0.WidgetResponse{{ID: widgetID, Name: "Gauge", Size: apiv0.SizeResponse{Width: 50, Height: 50}}},
		PresenceEnabled: true,
		Overlays: map[uuid.UUID]Highlight{
			widgetID: {
				Selections: []uiutil.PresenceAuthor{{Name: "Ada", Count: 2}, {Name: "Bob"}, {Name: "Cy"}, {Name: "Dee"}},
			},
		},
		SceneHover: []uiutil.PresenceAuthor{{Name: "Eve"}},
	}
	html := app.HTMLString(v.Render())
	for _, want := range []string{
		`data-presence-selection="Ada ×2, Bob, Cy +1"`,
		`data-presence-labels`,
		`data-presence-labels-compact`,
		`data-presence-count="5"`,
		`<summary`,
		`Ada ×2`,
		`+1`,
		`data-presence-scene-hover="Eve"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("view lacks %q: %s", want, html)
		}
	}
}

func TestView_HoverIsThinAndSelectionNoticeable(t *testing.T) {
	widgetID := uuid.New()
	v := &View{
		Scene:   apiv0.SceneResponse{ID: uuid.New(), Width: 100, Height: 100},
		Widgets: []apiv0.WidgetResponse{{ID: widgetID, Size: apiv0.SizeResponse{Width: 50, Height: 50}}},
		Overlays: map[uuid.UUID]Highlight{
			widgetID: {Hovers: []uiutil.PresenceAuthor{{Name: "Ada"}}},
		},
	}
	hover := app.HTMLString(v.Render())
	if !strings.Contains(hover, `data-presence-hover="Ada"`) || !strings.Contains(hover, "1px solid") {
		t.Errorf("hover highlight: %s", hover)
	}
	v.Overlays[widgetID] = Highlight{Selections: []uiutil.PresenceAuthor{{Name: "Ada"}}}
	selection := app.HTMLString(v.Render())
	if !strings.Contains(selection, `data-presence-selection="Ada"`) || !strings.Contains(selection, "3px solid") {
		t.Errorf("selection highlight: %s", selection)
	}
}
