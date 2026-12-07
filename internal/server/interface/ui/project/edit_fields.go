package project

import (
	"fmt"
	"strconv"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/uiutil"
)

// ── Editor fields ─────────────────────────────────────────────────────────────
//
// The properties editors hold text. A fresh server state is merged into them
// field by field: a field that still holds the old server value follows the
// new one, an unsaved edit is kept.

// ── Widget ────────────────────────────────────────────────────────────────────

// widgetEditFields is the widget properties editor's text, formatted as the
// editor shows it.
type widgetEditFields struct {
	name, posX, posY, posZ, width, height, originX, originY, rotation string
}

func widgetEditFieldsOf(w apiv0.WidgetResponse) widgetEditFields {
	return widgetEditFields{
		name:     w.Name,
		posX:     fmt.Sprintf("%.1f", w.Position.X),
		posY:     fmt.Sprintf("%.1f", w.Position.Y),
		posZ:     strconv.Itoa(w.Position.Z),
		width:    strconv.Itoa(w.Size.Width),
		height:   strconv.Itoa(w.Size.Height),
		originX:  fmt.Sprintf("%.3f", w.Origin.X),
		originY:  fmt.Sprintf("%.3f", w.Origin.Y),
		rotation: fmt.Sprintf("%.1f", w.Rotation.Degrees),
	}
}

func mergeWidgetEditFields(local, old, current widgetEditFields) widgetEditFields {
	m := uiutil.MergeField[string]
	return widgetEditFields{
		name:     m(local.name, old.name, current.name),
		posX:     m(local.posX, old.posX, current.posX),
		posY:     m(local.posY, old.posY, current.posY),
		posZ:     m(local.posZ, old.posZ, current.posZ),
		width:    m(local.width, old.width, current.width),
		height:   m(local.height, old.height, current.height),
		originX:  m(local.originX, old.originX, current.originX),
		originY:  m(local.originY, old.originY, current.originY),
		rotation: m(local.rotation, old.rotation, current.rotation),
	}
}

func (p *Project) syncEditingFields(w apiv0.WidgetResponse) {
	p.widgetEdit = widgetEditFieldsOf(w)
}

// mergeWidgetEditingFields updates each widget property field that still holds
// the old server value.
func (p *Project) mergeWidgetEditingFields(old, current apiv0.WidgetResponse) {
	p.widgetEdit = mergeWidgetEditFields(p.widgetEdit, widgetEditFieldsOf(old), widgetEditFieldsOf(current))
}

// ── Scene ─────────────────────────────────────────────────────────────────────

// sceneEditFields is the scene properties editor's text, formatted as the
// editor shows it.
type sceneEditFields struct {
	name, width, height, background string
}

func sceneEditFieldsOf(sc apiv0.SceneResponse) sceneEditFields {
	return sceneEditFields{
		name:       sc.Name,
		width:      strconv.Itoa(sc.Width),
		height:     strconv.Itoa(sc.Height),
		background: sc.BackgroundHTML,
	}
}

func mergeSceneEditFields(local, old, current sceneEditFields) sceneEditFields {
	m := uiutil.MergeField[string]
	return sceneEditFields{
		name:       m(local.name, old.name, current.name),
		width:      m(local.width, old.width, current.width),
		height:     m(local.height, old.height, current.height),
		background: m(local.background, old.background, current.background),
	}
}

// syncSceneEditingFields populates the Properties-panel editing state from
// the currently selected scene; with none, empties it.
func (p *Project) syncSceneEditingFields() {
	sc, ok := p.findScene(p.selectedSceneID)
	if !ok {
		p.sceneEdit = sceneEditFields{}
		return
	}
	p.sceneEdit = sceneEditFieldsOf(sc)
}

// mergeSceneEditingFields updates each scene property field that still holds
// the old server value.
func (p *Project) mergeSceneEditingFields(old, current apiv0.SceneResponse) {
	p.sceneEdit = mergeSceneEditFields(p.sceneEdit, sceneEditFieldsOf(old), sceneEditFieldsOf(current))
}

// ── Tag (task 102) ───────────────────────────────────────────────────────────

// tagEditFields is the Tag properties editor's text: the definition the person
// sees and types. supplierID is the ID of the supplying Device, "" for none;
// type is one of tagTypes.
type tagEditFields struct {
	name, description, tagType, supplierID string
}

func tagEditFieldsOf(t apiv0.TagResponse) tagEditFields {
	supplierID := ""
	if t.SupplierDeviceID != nil {
		supplierID = t.SupplierDeviceID.String()
	}
	return tagEditFields{
		name:        t.Name,
		description: t.Description,
		tagType:     t.Type,
		supplierID:  supplierID,
	}
}

func mergeTagEditFields(local, old, current tagEditFields) tagEditFields {
	m := uiutil.MergeField[string]
	return tagEditFields{
		name:        m(local.name, old.name, current.name),
		description: m(local.description, old.description, current.description),
		tagType:     m(local.tagType, old.tagType, current.tagType),
		supplierID:  m(local.supplierID, old.supplierID, current.supplierID),
	}
}

// syncTagEditingFields populates the Tag properties editor from the selected
// Tag; with none, empties it.
func (p *Project) syncTagEditingFields() {
	t, ok := p.findTag(p.selectedTagID)
	if !ok {
		p.tagEdit = tagEditFields{}
		return
	}
	p.tagEdit = tagEditFieldsOf(t)
}

// mergeTagEditingFields updates each Tag property field that still holds the
// old server value.
func (p *Project) mergeTagEditingFields(old, current apiv0.TagResponse) {
	p.tagEdit = mergeTagEditFields(p.tagEdit, tagEditFieldsOf(old), tagEditFieldsOf(current))
}

// ── Device (task 66_2) ───────────────────────────────────────────────────────

// deviceEditFields is the Device card's text: the definition the person sees
// and types. The protocol is read-only and stays out of it.
type deviceEditFields struct {
	name, comment string
}

func deviceEditFieldsOf(d apiv0.DeviceResponse) deviceEditFields {
	return deviceEditFields{name: d.Name, comment: d.Comment}
}

func mergeDeviceEditFields(local, old, current deviceEditFields) deviceEditFields {
	m := uiutil.MergeField[string]
	return deviceEditFields{
		name:    m(local.name, old.name, current.name),
		comment: m(local.comment, old.comment, current.comment),
	}
}

// syncDeviceEditingFields populates the Device card from the selected Device;
// with none, empties it.
func (p *Project) syncDeviceEditingFields() {
	d, ok := p.findDevice(p.selectedDeviceID)
	if !ok {
		p.deviceEdit = deviceEditFields{}
		return
	}
	p.deviceEdit = deviceEditFieldsOf(d)
}

// mergeDeviceEditingFields updates each Device property field that still
// holds the old server value.
func (p *Project) mergeDeviceEditingFields(old, current apiv0.DeviceResponse) {
	p.deviceEdit = mergeDeviceEditFields(p.deviceEdit, deviceEditFieldsOf(old), deviceEditFieldsOf(current))
}

// ── Environment (task 66_3) ─────────────────────────────────────────────────

// environmentEditFields is the Environment card's text: its name and its
// comment.
type environmentEditFields struct {
	name, comment string
}

func environmentEditFieldsOf(e apiv0.EnvironmentResponse) environmentEditFields {
	return environmentEditFields{name: e.Name, comment: e.Comment}
}

func mergeEnvironmentEditFields(local, old, current environmentEditFields) environmentEditFields {
	m := uiutil.MergeField[string]
	return environmentEditFields{
		name:    m(local.name, old.name, current.name),
		comment: m(local.comment, old.comment, current.comment),
	}
}

// syncEnvironmentEditingFields populates the Environment card from the selected
// Environment; with none, empties it.
func (p *Project) syncEnvironmentEditingFields() {
	e, ok := p.findEnvironment(p.selectedEnvironmentID)
	if !ok {
		p.environmentEdit = environmentEditFields{}
		return
	}
	p.environmentEdit = environmentEditFieldsOf(e)
}

// mergeEnvironmentEditingFields updates each Environment field that still holds
// the old server value.
func (p *Project) mergeEnvironmentEditingFields(old, current apiv0.EnvironmentResponse) {
	p.environmentEdit = mergeEnvironmentEditFields(p.environmentEdit, environmentEditFieldsOf(old), environmentEditFieldsOf(current))
}
