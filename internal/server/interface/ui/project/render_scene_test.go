package project

import (
	"context"
	"strings"
	"testing"

	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// canvasBackground is the background layer of the selected Scene's canvas.
func (f *fixture) canvasBackground(t *testing.T) string {
	t.Helper()
	sc, _ := f.p.findScene(f.p.selectedSceneID)
	layers := f.p.canvasLayers(sc.BackgroundHTML)
	bg, ok := layers[0].(*uiutil.SceneBackground)
	if !ok {
		t.Fatalf("the bottom layer is %T, want the background", layers[0])
	}
	if !strings.Contains(app.HTMLString(layers[1]), "radial-gradient") {
		t.Errorf("want the grid right over the background: %s", app.HTMLString(layers[1]))
	}
	return bg.HTML
}

func TestSceneCanvas_ShowsTheBackgroundUnderTheGrid(t *testing.T) {
	url, api := newServer(t)
	if _, err := api.CreateScene(context.Background(), apiv0.CreateSceneRequest{
		Name: "Main", Width: 800, Height: 600, BackgroundHTML: `<svg id="bg"></svg>`,
	}); err != nil {
		t.Fatalf("create scene: %v", err)
	}
	f := mount(t, url, api)

	if got := f.canvasBackground(t); got != `<svg id="bg"></svg>` {
		t.Errorf("background = %q", got)
	}
}

// The background keeps its place without HTML, so the Widgets' layer does not
// move when a background is added or removed.
func TestSceneCanvas_WithoutBackground_KeepsAnEmptyBackgroundLayer(t *testing.T) {
	url, api := newServer(t)
	createScene(t, api, "Main")
	f := mount(t, url, api)

	if got := f.canvasBackground(t); got != "" {
		t.Errorf("background = %q, want none", got)
	}
}

func TestSceneCanvas_ShowsTheSavedBackground(t *testing.T) {
	url, api := newServer(t)
	createScene(t, api, "Main")
	f := mount(t, url, api)

	f.p.sceneEdit.background = `<svg id="new"></svg>`
	f.p.saveSceneProperties(f.p.compoCtx)
	f.run()

	f.noToasts()
	if got := f.canvasBackground(t); got != `<svg id="new"></svg>` {
		t.Errorf("the saved background is not on the canvas: %q", got)
	}
}

// The dot grid does not depend on the theme: it is a light core in a dark ring,
// so one of the two contrasts with any background (task 41).
func TestCanvasGrid_IsATwoColouredDotIndependentOfTheTheme(t *testing.T) {
	html := app.HTMLString(renderCanvasGrid())
	if strings.Contains(html, "--dot-color") {
		t.Errorf("the grid still follows the theme: %s", html)
	}
	if got := strings.Count(html, "radial-gradient"); got != 2 {
		t.Errorf("the dot has %d gradients, want the core and its ring: %s", got, html)
	}
}

// TestScenesScreen_Layout: the scenes screen reads as the Library's editor
// (task 101): the Scenes are a list on the left with Create in its header, and
// the page of the Scene selected takes the rest of the screen — Details, the
// hub it opens on. The canvas, the WidgetTypes and the two Properties forms are
// pages of their own, not columns beside the list.
func TestScenesScreen_Layout(t *testing.T) {
	url, api := newServer(t)
	createScene(t, api, "First")
	createScene(t, api, "Second")
	f := mount(t, url, api)

	html := app.HTMLString(f.p.Render())
	last := -1
	for _, want := range []string{
		`data-scenes-list`,
		`data-scene-workspace`,
		`data-scene-details-page`,
	} {
		i := strings.Index(html, want)
		if i < 0 {
			t.Fatalf("the screen lacks %q: %s", want, html)
		}
		if i < last {
			t.Errorf("%q stands left of the part above it: %s", want, html)
		}
		last = i
	}
	for _, unwanted := range []string{
		`data-canvas-grid`, `data-widget-types-page`, `data-widget-properties-page`,
	} {
		if strings.Contains(html, unwanted) {
			t.Errorf("the scenes page draws %q beside the list: %s", unwanted, html)
		}
	}
	for _, want := range []string{
		"Scenes", `data-scene-create="1"`,
		`data-scene-row="1"`, "First", "Second", `data-scene-size="1"`,
		`data-scene-tab="details"`, `data-scene-tab="canvas"`,
		`data-scene-tab="widget-types"`, `data-scene-tab="scene-properties"`,
		`data-scene-tab="widget-properties"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the screen lacks %q: %s", want, html)
		}
	}
	if got := strings.Count(html, `data-selected="1"`); got != 1 {
		t.Errorf("the list lights %d rows, want the selected Scene alone: %s", got, html)
	}
}

// TestSceneList_SelectsAndRenamesInPlace: a row of the list shows its Scene on
// the canvas, and a double click — startEditingScene here — opens the name
// field in the row, whose commit renames the Scene (task 101).
func TestSceneList_SelectsAndRenamesInPlace(t *testing.T) {
	url, api := newServer(t)
	first := createScene(t, api, "First")
	createScene(t, api, "Second")
	f := mount(t, url, api)

	f.p.selectScene(f.p.compoCtx, first)
	f.run()
	if f.p.selectedSceneID != first {
		t.Fatalf("the row selected %v, want %v", f.p.selectedSceneID, first)
	}
	if html := app.HTMLString(f.p.renderSceneList()); !strings.Contains(html, `data-selected="1"`) {
		t.Errorf("the selected row is not lit: %s", html)
	}

	f.p.startEditingScene(first, "First")
	f.run()
	if html := app.HTMLString(f.p.renderSceneList()); !strings.Contains(html, `data-scene-name-input="1"`) {
		t.Fatalf("the row has no name field: %s", html)
	}

	f.p.editingSceneName = "Renamed"
	f.p.commitSceneEdit(f.p.compoCtx)
	f.run()
	f.noToasts()
	scenes, err := f.api.ListScenes(context.Background())
	if err != nil {
		t.Fatalf("server scenes: %v", err)
	}
	for _, sc := range scenes {
		if sc.ID == first && sc.Name != "Renamed" {
			t.Errorf("the Scene is named %q after the edit", sc.Name)
		}
	}
	if html := app.HTMLString(f.p.renderSceneList()); strings.Contains(html, `data-scene-name-input="1"`) {
		t.Errorf("the name field stays open after the commit: %s", html)
	}
}
