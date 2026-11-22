package project

import (
	"context"
	"strings"
	"testing"

	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/servertest"
)

// TestTagsPage_ShowsTheDefinition: a Tag's row carries its name, its type, its
// supplier and its description, the handle that arranges it; the form edits the
// whole definition and Delete is set apart from it (task 102).
func TestTagsPage_ShowsTheDefinition(t *testing.T) {
	url, api := newServer(t)
	tagID := createTag(t, api, "pump.speed", "integer")
	ctx := context.Background()
	found, err := api.GetTag(ctx, tagID)
	if err != nil {
		t.Fatalf("get the tag: %v", err)
	}
	if _, err := api.UpdateTagDefinition(ctx, tagID, apiv0.UpdateTagDefinitionRequest{
		Name: found.Name, Description: "pump speed at the inlet", Type: found.Type, Version: found.Version}); err != nil {
		t.Fatalf("describe the tag: %v", err)
	}

	f := mount(t, url, api)
	f.run()
	f.p.loadTags(f.p.compoCtx)
	f.run()
	f.p.toggleTags(f.p.compoCtx)
	f.p.selectTag(f.p.compoCtx, tagID)
	f.run()

	html := app.HTMLString(f.p.Render())
	for _, want := range []string{
		`data-tag-row="` + tagID.String() + `"`,
		`data-tag-grip="1"`,
		`data-tag-description="1"`,
		"pump speed at the inlet",
		`data-tag-field="name"`,
		`data-tag-field="description"`,
		`data-tag-field="type"`,
		`data-tag-field="supplier"`,
		`data-tag-danger="1"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the page lacks %q: %s", want, html)
		}
	}
	if strings.Contains(html, `data-tag-delete="1"`) && !strings.Contains(html, `data-tag-danger="1"`) {
		t.Errorf("Delete stands outside the properties: %s", html)
	}
}

// TestTagsPage_DeleteConfirmFollowsARenamedTag: a Tag renamed elsewhere while
// the confirmation is open updates the question and the name it asks to type,
// so the deletion stays possible (task 102).
func TestTagsPage_DeleteConfirmFollowsARenamedTag(t *testing.T) {
	url, api := newServer(t)
	tagID := createTag(t, api, "pump.speed", "integer")
	f := mount(t, url, api)
	f.run()
	f.p.loadTags(f.p.compoCtx)
	f.run()
	f.p.toggleTags(f.p.compoCtx)
	f.p.selectTag(f.p.compoCtx, tagID)
	f.run()

	f.p.startDeleteTag(f.p.compoCtx)
	f.run()
	if !f.p.confirm.Open || f.p.confirm.Name != "pump.speed" {
		t.Fatalf("the confirmation: open %v, name %q", f.p.confirm.Open, f.p.confirm.Name)
	}

	ctx := context.Background()
	found, err := api.GetTag(ctx, tagID)
	if err != nil {
		t.Fatalf("get the tag: %v", err)
	}
	if _, err := api.UpdateTagDefinition(ctx, tagID, apiv0.UpdateTagDefinitionRequest{
		Name: "pump.flow", Description: found.Description, Type: found.Type, Version: found.Version}); err != nil {
		t.Fatalf("rename the tag: %v", err)
	}
	f.p.loadTags(f.p.compoCtx)
	f.run()

	f.p.renderConfirm()
	if f.p.confirm.Name != "pump.flow" || !strings.Contains(f.p.confirm.Title, "pump.flow") {
		t.Fatalf("the confirmation did not follow the rename: %+v", f.p.confirm)
	}
	f.p.confirm.Value = "pump.flow"
	f.p.commitDeleteTag(f.p.compoCtx)
	f.run()
	f.noToasts()
}

// TestTagsPage_EditsTheDefinition: the form writes the name, the description
// and the type in one change of the Draft, and an unchanged form sends
// nothing (task 102).
func TestTagsPage_EditsTheDefinition(t *testing.T) {
	url, api := newServer(t)
	tagID := createTag(t, api, "pump.speed", "integer")
	f := mount(t, url, api)
	f.run()
	f.p.loadTags(f.p.compoCtx)
	f.run()
	f.p.selectTag(f.p.compoCtx, tagID)
	f.run()

	// Nothing typed: a blur of an untouched field writes nothing, so it cannot
	// raise a Version of its own.
	before, err := api.GetTag(context.Background(), tagID)
	if err != nil {
		t.Fatalf("get the tag: %v", err)
	}
	f.p.saveTagProperties(f.p.compoCtx)
	f.run()
	afterNoChange, err := api.GetTag(context.Background(), tagID)
	if err != nil {
		t.Fatalf("get the tag again: %v", err)
	}
	if afterNoChange.Version != before.Version {
		t.Errorf("an unchanged form raised the Version: %d, then %d", before.Version, afterNoChange.Version)
	}

	f.p.tagEdit.name = "pump.speed.2"
	f.p.tagEdit.description = "renamed by the test"
	f.p.tagEdit.tagType = "integer"
	f.p.saveTagProperties(f.p.compoCtx)
	f.run()
	f.noToasts()

	stored, err := api.GetTag(context.Background(), tagID)
	if err != nil {
		t.Fatalf("get the stored tag: %v", err)
	}
	if stored.Name != "pump.speed.2" || stored.Description != "renamed by the test" {
		t.Errorf("the stored definition: %+v", stored)
	}
}

// TestTagsPage_RenamesInPlace: a double click on a row edits its name, and the
// commit writes the whole definition (task 102).
func TestTagsPage_RenamesInPlace(t *testing.T) {
	url, api := newServer(t)
	tagID := createTag(t, api, "pump.speed", "integer")
	f := mount(t, url, api)
	f.run()
	f.p.loadTags(f.p.compoCtx)
	f.run()

	f.p.startEditingTag(tagID, "pump.speed")
	f.p.editingTagName = "pump.speed.renamed"
	f.p.commitTagEdit(f.p.compoCtx)
	f.run()
	f.noToasts()

	stored, err := api.GetTag(context.Background(), tagID)
	if err != nil {
		t.Fatalf("get the stored tag: %v", err)
	}
	if stored.Name != "pump.speed.renamed" {
		t.Errorf("the stored name is %q", stored.Name)
	}
}

// TestTagOrder_MovePersists: a drop stores the whole order as the person's
// setting — no Draft Version, no DraftChange — and the list keeps the
// arrangement after the stored one is read again (task 102; ADR 0024).
func TestTagOrder_MovePersists(t *testing.T) {
	url, api := newServer(t)
	first := createTag(t, api, "a.tag", "integer")
	second := createTag(t, api, "b.tag", "integer")
	f := mount(t, url, api)
	f.run()

	if shown := f.p.shownTags(); len(shown) != 2 || shown[0].ID != first {
		t.Fatalf("the list starts as %v, want the server's order", tagIDs(shown))
	}
	f.p.moveTag(f.p.compoCtx, 0, 1)
	f.run()
	f.noToasts()

	if shown := f.p.shownTags(); len(shown) != 2 || shown[0].ID != second || shown[1].ID != first {
		t.Errorf("the list after the drop is %v, want the second Tag first", tagIDs(shown))
	}
	order, err := f.p.client.TagOrder(context.Background(), servertest.MainProject)
	if err != nil {
		t.Fatalf("read the stored order: %v", err)
	}
	if order.Version != 1 {
		t.Errorf("the stored order is at version %d, want 1", order.Version)
	}
	if len(order.TagIDs) != 2 || order.TagIDs[0] != second || order.TagIDs[1] != first {
		t.Errorf("the stored order is %v, want the second Tag first", order.TagIDs)
	}

	// The stored arrangement survives a reread, as it does a reload.
	f.p.loadTagOrder(f.p.compoCtx)
	f.run()
	if shown := f.p.shownTags(); len(shown) != 2 || shown[0].ID != second {
		t.Errorf("the reread order is %v, want the second Tag first", tagIDs(shown))
	}
}

// tagIDs is the IDs of the Tags in shown order, for a failure message.
func tagIDs(tags []apiv0.TagResponse) []string {
	ids := make([]string, len(tags))
	for i, t := range tags {
		ids[i] = t.Name
	}
	return ids
}
