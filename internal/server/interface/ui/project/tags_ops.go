package project

import (
	"context"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

func (p *Project) createTag(ctx app.Context) {
	if p.waitMoves(ctx, func(ctx app.Context) { p.createTag(ctx) }) {
		return
	}
	req := apiv0.CreateTagRequest{Name: p.newTagName, Type: p.newTagType}
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.CreateTagResponse, error) {
		return content.CreateTag(c, req)
	}, func(ctx app.Context, created apiv0.CreateTagResponse) {
		p.creatingTag = false
		p.newTagName = ""
		p.newTagType = ""
		p.selectedTagID = created.ID
		p.tagVersions.Touch(created.ID)
		uiutil.StoreID(ctx, p.selectionKey(tagIDKey), created.ID)
		p.loadTags(ctx)
		p.loadDraftState(ctx)
	}, p.rejectedTagEdit)
}

func (p *Project) deleteTag(ctx app.Context) {
	if p.waitMoves(ctx, func(ctx app.Context) { p.deleteTag(ctx) }) {
		return
	}
	deletedID := p.selectedTagID
	if deletedID == uuid.Nil {
		return
	}
	mark := p.markDraft()
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.TagResponse, error) {
		return content.DeleteTag(c, deletedID, p.draftVersion())
	}, func(ctx app.Context, deleted apiv0.TagResponse) {
		p.observeDraftVersion(mark, deleted.Version)
		if p.selectedTagID == deletedID {
			p.selectedTagID = uuid.Nil
			p.tagsScreen = tagsList
			uiutil.StoreID(ctx, p.selectionKey(tagIDKey), uuid.Nil)
		}
		p.loadTags(ctx)
		p.loadDraftState(ctx)
	}, p.rejectedTagEdit)
}

// rejectedTagEdit is the error handler of a write of a Tag: on a conflict the
// Tag list, which another write made stale, is reread with the Draft's Version.
func (p *Project) rejectedTagEdit(ctx app.Context, err error) {
	p.rejectedDraftWrite(ctx, err, p.loadTags)
}

// ── The Tags page (task 98) ─────────────────────────────────────────────────

// selectTag shows the properties of a tag and, on a phone, the pane they are
// in.
func (p *Project) selectTag(ctx app.Context, id uuid.UUID) {
	p.selectedTagID = id
	p.creatingTag = false
	p.tagsScreen = tagsDetails
	uiutil.StoreID(ctx, p.selectionKey(tagIDKey), id)
}

// startTagCreation opens the form of a new tag; the Draft holds no name yet.
func (p *Project) startTagCreation(ctx app.Context) {
	p.creatingTag = true
	p.newTagName = "New Tag"
	p.newTagType = "string"
	p.selectedTagID = uuid.Nil
	p.tagsScreen = tagsDetails
	uiutil.StoreID(ctx, p.selectionKey(tagIDKey), uuid.Nil)
}

// cancelTagCreation drops the form of a new tag and returns to the list, which
// is the pane a phone showed before it.
func (p *Project) cancelTagCreation() {
	p.creatingTag = false
	p.newTagName = ""
	p.newTagType = ""
	p.tagsScreen = tagsList
}

// backToTagList returns to the list of the tags, the pane a phone shows alone
// (task 98).
func (p *Project) backToTagList() { p.tagsScreen = tagsList }
