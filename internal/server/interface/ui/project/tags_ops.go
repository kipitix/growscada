package project

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/apiclient"
	"github.com/kipitix/growscada/internal/server/interface/ui/toast"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// createTag creates the Tag of the "New Tag" form: its name, description, type
// and supplier (task 102).
func (p *Project) createTag(ctx app.Context) {
	if p.waitMoves(ctx, func(ctx app.Context) { p.createTag(ctx) }) {
		return
	}
	req := apiv0.CreateTagRequest{
		Name:        p.newTagName,
		Description: p.newTagDescription,
		Type:        p.newTagType,
	}
	if p.newTagSupplierID != uuid.Nil {
		supplier := p.newTagSupplierID
		req.SupplierDeviceID = &supplier
	}
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.CreateTagResponse, error) {
		return content.CreateTag(c, req)
	}, func(ctx app.Context, created apiv0.CreateTagResponse) {
		p.creatingTag = false
		p.newTagName = ""
		p.newTagDescription = ""
		p.newTagType = ""
		p.newTagSupplierID = uuid.Nil
		p.selectedTagID = created.ID
		p.tagVersions.Touch(created.ID)
		uiutil.StoreID(ctx, p.selectionKey(tagIDKey), created.ID)
		p.loadTags(ctx)
		p.loadDraftState(ctx)
		p.syncTagEditingFields()
	}, p.rejectedTagEdit)
}

// saveTagProperties writes the whole definition the Tag form shows, at the
// Draft's Version. An unchanged form sends nothing, so leaving a field never
// raises a Version of its own (task 102).
func (p *Project) saveTagProperties(ctx app.Context) {
	ctx = p.compoCtx
	if p.creatingTag {
		return
	}
	selected, ok := p.findTag(p.selectedTagID)
	if !ok {
		return
	}
	fields := p.tagEdit
	if fields == tagEditFieldsOf(selected) {
		return
	}
	p.saveTagDefinition(ctx, selected.ID, fields)
}

// saveTagDefinition states the whole definition of a Tag: the form of the Tag
// properties and the rename of a row both end here.
func (p *Project) saveTagDefinition(ctx app.Context, tagID uuid.UUID, fields tagEditFields) {
	if p.waitMoves(ctx, func(ctx app.Context) { p.saveTagDefinition(ctx, tagID, fields) }) {
		return
	}
	req := apiv0.UpdateTagDefinitionRequest{
		Name:        fields.name,
		Description: fields.description,
		Type:        fields.tagType,
		Version:     p.draftVersion(),
	}
	if fields.supplierID != "" {
		supplier, err := uuid.Parse(fields.supplierID)
		if err != nil {
			ctx.NewActionWithValue(toast.ActionAdd, toast.ClientError(fmt.Errorf("supplier: %w", err)))
			p.syncTagEditingFields()
			return
		}
		req.SupplierDeviceID = &supplier
	}
	mark := p.markDraft()
	callContent(p, func(c context.Context, content *apiclient.ProjectClient) (apiv0.UpdateTagDefinitionResponse, error) {
		return content.UpdateTagDefinition(c, tagID, req)
	}, func(ctx app.Context, updated apiv0.UpdateTagDefinitionResponse) {
		p.observeDraftVersion(mark, updated.Version)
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
			p.tagEdit = tagEditFields{}
			uiutil.StoreID(ctx, p.selectionKey(tagIDKey), uuid.Nil)
		}
		p.loadTags(ctx)
		p.loadDraftState(ctx)
	}, p.rejectedTagEdit)
}

// startDeleteTag opens the modal confirmation of the selected Tag's removal:
// the name is typed there, as it is on every page (task 101).
func (p *Project) startDeleteTag(ctx app.Context) {
	tag, ok := p.findTag(p.selectedTagID)
	if p.creatingTag || !ok {
		return
	}
	p.deletingTagID = tag.ID
	p.confirm = uiutil.Confirm{
		Open:      true,
		Danger:    true,
		Label:     "Delete",
		Title:     `Delete the tag "` + tag.Name + `"?`,
		Name:      tag.Name,
		OnInput:   func(_ app.Context, value string) { p.confirm.Value = value },
		OnConfirm: p.commitDeleteTag,
		OnCancel:  p.cancelDeleteTag,
	}
	ctx.Update()
}

// cancelDeleteTag closes the confirmation without a request.
func (p *Project) cancelDeleteTag(ctx app.Context) {
	p.deletingTagID = uuid.Nil
	p.confirm = uiutil.Confirm{}
	ctx.Update()
}

// commitDeleteTag removes the Tag once its name is typed: the server is asked
// only then, and a name that does not match keeps the confirmation open.
func (p *Project) commitDeleteTag(ctx app.Context) {
	if p.deletingTagID == uuid.Nil {
		return
	}
	tag, ok := p.findTag(p.deletingTagID)
	if !ok {
		p.cancelDeleteTag(ctx)
		return
	}
	if strings.TrimSpace(p.confirm.Value) != tag.Name {
		p.confirm.Error = "The name does not match"
		ctx.Update()
		return
	}
	p.deletingTagID = uuid.Nil
	p.confirm = uiutil.Confirm{}
	p.deleteTag(ctx)
}

// rejectedTagEdit is the error handler of a write of a Tag: on a conflict the
// Tag list, which another write made stale, is reread with the Draft's Version.
func (p *Project) rejectedTagEdit(ctx app.Context, err error) {
	p.rejectedDraftWrite(ctx, err, p.loadTags)
}

// ── The Tags page (task 98, task 102) ──────────────────────────────────────

// selectTag shows the properties of a tag and, on a phone, the pane they are
// in. The form follows the definition the list holds.
func (p *Project) selectTag(ctx app.Context, id uuid.UUID) {
	p.selectedTagID = id
	p.creatingTag = false
	p.tagsScreen = tagsDetails
	p.syncTagEditingFields()
	uiutil.StoreID(ctx, p.selectionKey(tagIDKey), id)
}

// startEditingTag opens the name of a row for an edit in place (task 102).
func (p *Project) startEditingTag(id uuid.UUID, name string) {
	p.editingTagID = id
	p.editingTagName = name
}

// commitTagEdit renames the Tag whose row is edited in place: an empty or
// unchanged name only closes the editor.
func (p *Project) commitTagEdit(ctx app.Context) {
	if p.waitMoves(ctx, func(ctx app.Context) { p.commitTagEdit(ctx) }) {
		return
	}
	if p.editingTagID == uuid.Nil {
		return
	}
	id := p.editingTagID
	name := strings.TrimSpace(p.editingTagName)
	p.editingTagID = uuid.Nil
	p.editingTagName = ""
	found, ok := p.findTag(id)
	if !ok || name == "" || name == found.Name {
		return
	}
	fields := tagEditFieldsOf(found)
	fields.name = name
	if p.selectedTagID == id {
		p.tagEdit.name = name
	}
	p.saveTagDefinition(ctx, id, fields)
}

// startTagCreation opens the form of a new tag; the Draft holds no name yet.
func (p *Project) startTagCreation(ctx app.Context) {
	p.creatingTag = true
	p.newTagName = "New Tag"
	p.newTagDescription = ""
	p.newTagType = "string"
	p.newTagSupplierID = uuid.Nil
	p.selectedTagID = uuid.Nil
	p.tagEdit = tagEditFields{}
	p.tagsScreen = tagsDetails
	uiutil.StoreID(ctx, p.selectionKey(tagIDKey), uuid.Nil)
}

// cancelTagCreation drops the form of a new tag and returns to the list, which
// is the pane a phone showed before it.
func (p *Project) cancelTagCreation() {
	p.creatingTag = false
	p.newTagName = ""
	p.newTagDescription = ""
	p.newTagType = ""
	p.newTagSupplierID = uuid.Nil
	p.tagsScreen = tagsList
}

// backToTagList returns to the list of the tags, the pane a phone shows alone
// (task 98).
func (p *Project) backToTagList() { p.tagsScreen = tagsList }
