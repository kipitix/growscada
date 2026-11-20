package project

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/servertest"
)

// TestSceneOrder_RowsCarryAGripAndNoDelete: the Scenes are arranged like the
// Library's list of WidgetTypes — a handle on every row — and Delete left the
// rows for the page of the Scene (task 101).
func TestSceneOrder_RowsCarryAGripAndNoDelete(t *testing.T) {
	url, api := newServer(t)
	createScene(t, api, "First")
	createScene(t, api, "Second")
	f := mount(t, url, api)

	html := app.HTMLString(f.p.renderSceneList())
	if strings.Contains(html, `data-scene-delete`) {
		t.Errorf("a row still carries Delete: %s", html)
	}
	if got := strings.Count(html, `data-scene-grip="1"`); got != 2 {
		t.Errorf("the list draws %d handles, want one per row: %s", got, html)
	}
	if !strings.Contains(html, `role="listbox"`) || !strings.Contains(html, `aria-label="Scenes"`) {
		t.Errorf("the list is not one listbox: %s", html)
	}
	if !strings.Contains(html, `data-scene-row`) || !strings.Contains(html, `role="option"`) {
		t.Errorf("the rows are not options of the list: %s", html)
	}
}

// TestSceneOrder_MovePersists: a drop stores the whole order at the Draft's
// project as the person's setting — no Draft Version, no DraftChange — and the
// list keeps the arrangement after the stored one is read again (task 101;
// ADR 0024).
func TestSceneOrder_MovePersists(t *testing.T) {
	url, api := newServer(t)
	first := createScene(t, api, "First")
	second := createScene(t, api, "Second")
	f := mount(t, url, api)
	f.run()

	if shown := f.p.shownScenes(); len(shown) != 2 || shown[0].ID != first {
		t.Fatalf("the list starts as %v, want the server's order", sceneIDs(shown))
	}
	f.p.moveScene(f.p.compoCtx, 0, 1)
	f.run()
	f.noToasts()

	if shown := f.p.shownScenes(); len(shown) != 2 || shown[0].ID != second || shown[1].ID != first {
		t.Errorf("the list after the drop is %v, want the second Scene first", sceneIDs(shown))
	}
	order, err := f.p.client.SceneOrder(context.Background(), servertest.MainProject)
	if err != nil {
		t.Fatalf("read the stored order: %v", err)
	}
	if order.Version != 1 {
		t.Errorf("the stored order is at version %d, want 1", order.Version)
	}
	if len(order.SceneIDs) != 2 || order.SceneIDs[0] != second || order.SceneIDs[1] != first {
		t.Errorf("the stored order is %v, want the second Scene first", order.SceneIDs)
	}

	// The stored arrangement survives a reread, as it does a reload.
	f.p.loadSceneOrder(f.p.compoCtx)
	f.run()
	if shown := f.p.shownScenes(); len(shown) != 2 || shown[0].ID != second {
		t.Errorf("the reread order is %v, want the second Scene first", sceneIDs(shown))
	}
}

// TestSceneOrder_StoredOrderLeadsAndNewScenesFollow: the Scenes the person
// placed come first, in their order, and a Scene created since follows them in
// the server's order — the order is a view of the list, never an invariant
// about it (task 101; ADR 0024).
func TestSceneOrder_StoredOrderLeadsAndNewScenesFollow(t *testing.T) {
	url, api := newServer(t)
	first := createScene(t, api, "First")
	second := createScene(t, api, "Second")
	f := mount(t, url, api)
	f.run()

	if _, err := f.p.client.SetSceneOrder(context.Background(), servertest.MainProject, 0,
		[]uuid.UUID{second, first}); err != nil {
		t.Fatalf("store the order: %v", err)
	}
	f.p.loadSceneOrder(f.p.compoCtx)
	f.run()
	if shown := f.p.shownScenes(); len(shown) != 2 || shown[0].ID != second || shown[1].ID != first {
		t.Fatalf("the stored order is %v, want the second Scene first", sceneIDs(shown))
	}

	third := createScene(t, api, "Third")
	f.p.loadScenes(f.p.compoCtx)
	f.run()
	shown := f.p.shownScenes()
	if len(shown) != 3 || shown[0].ID != second || shown[2].ID != third {
		t.Errorf("the new Scene is %v, want it after the placed ones", sceneIDs(shown))
	}
}

// TestSceneOrder_Keyboard: the arrows step the selection and Alt with an arrow
// moves the selected Scene, as the Library's list works (task 101).
func TestSceneOrder_Keyboard(t *testing.T) {
	url, api := newServer(t)
	first := createScene(t, api, "First")
	second := createScene(t, api, "Second")
	f := mount(t, url, api)
	f.run()

	f.p.selectScene(f.p.compoCtx, first)
	f.run()
	f.p.stepSceneSelection(f.p.compoCtx, 1)
	f.run()
	if f.p.selectedSceneID != second {
		t.Fatalf("the arrow selected %v, want the second Scene", f.p.selectedSceneID)
	}
	f.p.moveSelectedScene(f.p.compoCtx, -1)
	f.run()
	f.noToasts()
	if shown := f.p.shownScenes(); len(shown) != 2 || shown[0].ID != second {
		t.Errorf("Alt+Arrow left the list as %v, want the second Scene first", sceneIDs(shown))
	}
}

// sceneIDs is the IDs of scenes in the order shown, for the failure messages.
func sceneIDs(scenes []apiv0.SceneResponse) []uuid.UUID {
	ids := make([]uuid.UUID, len(scenes))
	for i, sc := range scenes {
		ids[i] = sc.ID
	}
	return ids
}
