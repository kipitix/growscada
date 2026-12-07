package project

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/eventlog"
	"github.com/kipitix/growscada/internal/server/interface/ui/tagstate"
)

// createDevice arranges a Device of the simulation protocol through the API,
// as another user would.
func createDevice(t *testing.T, api *testAPI, name string) uuid.UUID {
	t.Helper()
	created, err := api.CreateDevice(context.Background(), apiv0.CreateDeviceRequest{
		Name: name, Protocol: "simulation", Config: apiv0.JSONObject(`{}`),
	})
	if err != nil {
		t.Fatalf("create the device %q: %v", name, err)
	}
	return created.ID
}

// openDevicesPage mounts a Project, opens the Devices page and runs what it
// started: the Devices and the tokens are read.
func openDevicesPage(t *testing.T) *fixture {
	t.Helper()
	f := startProject(t)
	f.run()
	f.p.toggleDevices(f.p.compoCtx)
	f.run()
	return f
}

// TestDevicesPage_SortsSelectsAndRenames: the list is by name without a
// letter case and without a handle, a click selects the Device, a double
// click renames it in place (task 66_2).
func TestDevicesPage_SortsSelectsAndRenames(t *testing.T) {
	url, api := newServer(t)
	beta := createDevice(t, api, "beta")
	alpha := createDevice(t, api, "Alpha")
	createDevice(t, api, "gamma")

	f := mount(t, url, api)
	f.run()
	f.p.loadDevices(f.p.compoCtx)
	f.run()

	shown := f.p.sortedDevices()
	if len(shown) != 3 || shown[0].ID != alpha || shown[1].ID != beta || shown[2].Name != "gamma" {
		names := []string{}
		for _, d := range shown {
			names = append(names, d.Name)
		}
		t.Fatalf("the list is %v, want Alpha, beta, gamma", names)
	}

	f.p.toggleDevices(f.p.compoCtx)
	f.run()
	html := app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-device-row="`+alpha.String()+`"`) {
		t.Fatalf("the list does not show the device: %s", html)
	}
	if strings.Contains(html, "data-tag-grip") || strings.Contains(html, "data-device-grip") {
		t.Errorf("the list has a drag handle: %s", html)
	}

	f.p.selectDevice(f.p.compoCtx, alpha)
	f.run()
	if f.p.selectedDeviceID != alpha || f.p.devicesScreen != devicesDetails {
		t.Fatalf("selected %v on pane %q", f.p.selectedDeviceID, f.p.devicesScreen)
	}

	f.p.startEditingDevice(alpha, "Alpha")
	f.p.editingDeviceName = "alpha-renamed"
	f.p.commitDeviceEdit(f.p.compoCtx)
	f.run()
	f.noToasts()

	stored, err := api.GetDevice(context.Background(), alpha)
	if err != nil {
		t.Fatalf("get the stored device: %v", err)
	}
	if stored.Name != "alpha-renamed" {
		t.Errorf("the stored name is %q", stored.Name)
	}
}

// TestDevicesPage_EmptyList: a project without Devices says so (task 66_2).
func TestDevicesPage_EmptyList(t *testing.T) {
	f := openDevicesPage(t)
	html := app.HTMLString(f.p.Render())
	if !strings.Contains(html, "No devices yet: create one to get started.") {
		t.Errorf("the empty list does not say itself: %s", html)
	}
}

// TestDevicesPage_Creates: the form creates the Device with an empty config
// at the Draft's Version; the created Device is selected, the form closed,
// the list reread (task 66_2).
func TestDevicesPage_Creates(t *testing.T) {
	f := openDevicesPage(t)

	f.p.startDeviceCreation(f.p.compoCtx)
	f.p.newDeviceName = "pump-controller"
	f.p.newDeviceComment = "the bench pump"
	f.p.createDevice(f.p.compoCtx)
	f.run()
	f.noToasts()

	if f.p.creatingDevice {
		t.Fatal("the form stayed open after the creation")
	}
	created, err := f.api.GetDevice(context.Background(), f.p.selectedDeviceID)
	if err != nil {
		t.Fatalf("get the created device: %v", err)
	}
	if created.Name != "pump-controller" || created.Comment != "the bench pump" || created.Protocol != "simulation" {
		t.Errorf("the created device: %+v", created)
	}
	if f.p.devicesScreen != devicesDetails {
		t.Errorf("the created device is not shown: pane %q", f.p.devicesScreen)
	}
}

// TestDevicesPage_CreateRefusals: the name taken lands under the name, a
// stale Version follows the general rule — the content and the stack reread,
// the text kept (task 66_2).
func TestDevicesPage_CreateRefusals(t *testing.T) {
	url, api := newServer(t)
	createDevice(t, api, "dup")
	f := mount(t, url, api)
	f.run()
	f.p.toggleDevices(f.p.compoCtx)
	f.run()

	f.p.startDeviceCreation(f.p.compoCtx)
	f.p.newDeviceName = "dup"
	f.p.createDevice(f.p.compoCtx)
	f.run()
	f.noToasts()
	if !strings.Contains(f.p.newDeviceNameError, "already taken") {
		t.Errorf("the name refusal: %q", f.p.newDeviceNameError)
	}
	if !f.p.creatingDevice || f.p.newDeviceName != "dup" {
		t.Errorf("the form lost its text: creating %v, name %q", f.p.creatingDevice, f.p.newDeviceName)
	}

	// A write of another tab makes the form's Version stale.
	if _, err := api.CreateDevice(context.Background(), apiv0.CreateDeviceRequest{
		Name: "other-tab", Protocol: "simulation", Config: apiv0.JSONObject(`{}`),
	}); err != nil {
		t.Fatalf("bump the Draft: %v", err)
	}
	f.p.newDeviceName = "after-conflict"
	f.p.createDevice(f.p.compoCtx)
	f.run()
	f.oneToast()
	if !f.p.creatingDevice || f.p.newDeviceName != "after-conflict" {
		t.Errorf("the draft_conflict lost the text: creating %v, name %q", f.p.creatingDevice, f.p.newDeviceName)
	}

	// The Version is reread: the retry goes through.
	f.p.createDevice(f.p.compoCtx)
	f.run()
	f.noToasts()
	if f.p.creatingDevice {
		t.Error("the retry after the reread did not create the Device")
	}
}

// TestDevicesPage_EditsTheCard: the name and the comment write in one PUT at
// the Draft's Version, and an unchanged field sends nothing (task 66_2).
func TestDevicesPage_EditsTheCard(t *testing.T) {
	url, api := newServer(t)
	deviceID := createDevice(t, api, "pump")
	f := mount(t, url, api)
	f.run()
	f.p.loadDevices(f.p.compoCtx)
	f.run()
	f.p.selectDevice(f.p.compoCtx, deviceID)
	f.run()

	before, err := api.GetDevice(context.Background(), deviceID)
	if err != nil {
		t.Fatalf("get the device: %v", err)
	}
	f.p.saveDeviceProperties(f.p.compoCtx)
	f.run()
	afterNoChange, err := api.GetDevice(context.Background(), deviceID)
	if err != nil {
		t.Fatalf("get the device again: %v", err)
	}
	if afterNoChange.Version != before.Version {
		t.Errorf("an unchanged card raised the Version: %d, then %d", before.Version, afterNoChange.Version)
	}

	f.p.deviceEdit.name = "pump-renamed"
	f.p.deviceEdit.comment = "the bench pump"
	f.p.saveDeviceProperties(f.p.compoCtx)
	f.run()
	f.noToasts()

	stored, err := api.GetDevice(context.Background(), deviceID)
	if err != nil {
		t.Fatalf("get the stored device: %v", err)
	}
	if stored.Name != "pump-renamed" || stored.Comment != "the bench pump" || stored.Protocol != "simulation" {
		t.Errorf("the stored device: %+v", stored)
	}

	// The server's refusal lands under the field, the text kept.
	f.p.loadDevices(f.p.compoCtx)
	f.run()
	f.p.deviceEdit.name = ""
	f.p.saveDeviceProperties(f.p.compoCtx)
	f.run()
	f.noToasts()
	if f.p.deviceEditError == "" {
		t.Error("the refusal of an empty name did not land under the field")
	}
	if f.p.deviceEdit.name != "" {
		t.Errorf("the refusal lost the text: name %q", f.p.deviceEdit.name)
	}
}

// TestDevicesPage_ConfigWritesEveryKind: a row of each pattern kind goes to
// the server as the protocol's JSON, one PUT with the Version of the Draft
// each (task 66_2).
func TestDevicesPage_ConfigWritesEveryKind(t *testing.T) {
	url, api := newServer(t)
	tags := map[string]uuid.UUID{}
	for _, name := range []string{"t.constant", "t.ramp", "t.sine", "t.walk", "t.step"} {
		tags[name] = createTag(t, api, name, "integer")
	}
	deviceID := createDevice(t, api, "sim")

	f := mount(t, url, api)
	f.run()
	f.p.loadTags(f.p.compoCtx)
	f.p.loadDevices(f.p.compoCtx)
	f.run()
	f.p.toggleDevices(f.p.compoCtx)
	f.p.selectDevice(f.p.compoCtx, deviceID)
	f.run()

	add := func(tag, kind string, fields map[string]string) {
		t.Helper()
		f.p.startAddConfigRow(f.p.compoCtx)
		row := &f.p.configRows[len(f.p.configRows)-1]
		row.tag = tag
		row.kind = kind
		row.fields = fields
		f.p.commitConfigRow(f.p.compoCtx)
		f.run()
		f.noToasts()
		if f.p.configError != "" {
			t.Fatalf("the row of %q was refused: %s", tag, f.p.configError)
		}
		if f.p.addingConfigRow {
			t.Fatalf("the row of %q did not close after the write", tag)
		}
	}
	add("t.constant", "constant", map[string]string{"value": "12"})
	add("t.ramp", "ramp", map[string]string{"start": "0", "rate": "1", "max": "100"})
	add("t.sine", "sine", map[string]string{"offset": "5", "amplitude": "2", "period": "1s"})
	add("t.walk", "random_walk", map[string]string{"start": "0", "step": "1", "min": "-10", "max": "10"})
	add("t.step", "step", map[string]string{"values": "1, 2, 3", "hold": "500ms"})

	stored, err := api.GetDevice(context.Background(), deviceID)
	if err != nil {
		t.Fatalf("get the stored device: %v", err)
	}
	config := string(stored.Config)
	for _, want := range []string{
		`"t.constant"`, `"kind":"constant"`, `"value":12`,
		`"t.ramp"`, `"rate":1`, `"max":100`,
		`"t.sine"`, `"period":"1s"`,
		`"t.walk"`, `"min":-10`,
		`"t.step"`, `"values":[1,2,3]`, `"hold":"500ms"`,
	} {
		if !strings.Contains(config, want) {
			t.Errorf("the stored config lacks %s: %s", want, config)
		}
	}
	if len(f.p.configRows) != 5 {
		t.Errorf("the card holds %d rows after the writes, want 5", len(f.p.configRows))
	}
}

// TestDevicesPage_ConfigRefusalKeepsTheText: the server is the only
// validator; its refusal lands under the table, the text kept, and the
// corrected row goes through (task 66_2).
func TestDevicesPage_ConfigRefusalKeepsTheText(t *testing.T) {
	url, api := newServer(t)
	createTag(t, api, "speed", "integer")
	deviceID := createDevice(t, api, "sim")

	f := mount(t, url, api)
	f.run()
	f.p.loadTags(f.p.compoCtx)
	f.p.loadDevices(f.p.compoCtx)
	f.run()
	f.p.selectDevice(f.p.compoCtx, deviceID)
	f.run()

	f.p.startAddConfigRow(f.p.compoCtx)
	row := &f.p.configRows[len(f.p.configRows)-1]
	row.tag = "speed"
	row.kind = "ramp"
	row.fields = map[string]string{"start": "10", "rate": "1", "max": "5"}
	f.p.commitConfigRow(f.p.compoCtx)
	f.run()
	f.noToasts()
	if f.p.configError == "" {
		t.Fatal("an invalid ramp was not refused")
	}
	if !f.p.addingConfigRow || len(f.p.configRows) != 1 || f.p.configRows[0].fields["max"] != "5" {
		t.Errorf("the refusal lost the text: %+v", f.p.configRows)
	}

	f.p.configRows[0].fields["max"] = "100"
	f.p.commitConfigRow(f.p.compoCtx)
	f.run()
	f.noToasts()
	if f.p.configError != "" || f.p.addingConfigRow {
		t.Errorf("the corrected row did not go through: error %q, adding %v", f.p.configError, f.p.addingConfigRow)
	}
}

// TestDevicesPage_ConfigRemoveRow: the trash of a row asks, and the config
// goes without it (task 66_2).
func TestDevicesPage_ConfigRemoveRow(t *testing.T) {
	url, api := newServer(t)
	createTag(t, api, "speed", "integer")
	createTag(t, api, "flow", "integer")
	deviceID := createDevice(t, api, "sim")
	ctx := context.Background()
	device, err := api.GetDevice(ctx, deviceID)
	if err != nil {
		t.Fatalf("get the device: %v", err)
	}
	if _, err := api.UpdateDevice(ctx, deviceID, apiv0.UpdateDeviceRequest{
		Name: "sim", Protocol: "simulation", Version: device.Version,
		Config: apiv0.JSONObject(`{"tags": [
			{"tag": "speed", "pattern": {"kind": "constant", "value": 1}},
			{"tag": "flow", "pattern": {"kind": "constant", "value": 2}}
		]}`),
	}); err != nil {
		t.Fatalf("configure the device: %v", err)
	}

	f := mount(t, url, api)
	f.run()
	f.p.loadTags(f.p.compoCtx)
	f.p.loadDevices(f.p.compoCtx)
	f.run()
	f.p.selectDevice(f.p.compoCtx, deviceID)
	f.run()
	if len(f.p.configRows) != 2 {
		t.Fatalf("the card parsed %d rows, want 2", len(f.p.configRows))
	}

	f.p.startRemoveConfigRow(f.p.compoCtx, 0)
	f.run()
	if !f.p.confirm.Open {
		t.Fatal("the removal did not ask")
	}
	f.p.commitRemoveConfigRow(f.p.compoCtx, 0)
	f.run()
	f.noToasts()

	stored, err := api.GetDevice(ctx, deviceID)
	if err != nil {
		t.Fatalf("get the stored device: %v", err)
	}
	config := string(stored.Config)
	if strings.Contains(config, "speed") || !strings.Contains(config, "flow") {
		t.Errorf("the stored config: %s, want the flow row alone", config)
	}
}

// TestDevicesPage_ConfigOpenRowIsNotSent: a write of an existing row while the
// "+" row is still being typed sends the existing rows alone — the unfinished
// row neither blocks the change with a refusal nor goes without its tick — and
// the open row stays open (task 66_2).
func TestDevicesPage_ConfigOpenRowIsNotSent(t *testing.T) {
	url, api := newServer(t)
	createTag(t, api, "speed", "integer")
	deviceID := createDevice(t, api, "sim")
	ctx := context.Background()
	device, err := api.GetDevice(ctx, deviceID)
	if err != nil {
		t.Fatalf("get the device: %v", err)
	}
	if _, err := api.UpdateDevice(ctx, deviceID, apiv0.UpdateDeviceRequest{
		Name: "sim", Protocol: "simulation", Version: device.Version,
		Config: apiv0.JSONObject(`{"tags": [
			{"tag": "speed", "pattern": {"kind": "constant", "value": 1}}
		]}`),
	}); err != nil {
		t.Fatalf("configure the device: %v", err)
	}

	f := mount(t, url, api)
	f.run()
	f.p.loadTags(f.p.compoCtx)
	f.p.loadDevices(f.p.compoCtx)
	f.run()
	f.p.selectDevice(f.p.compoCtx, deviceID)
	f.run()

	f.p.startAddConfigRow(f.p.compoCtx)
	if len(f.p.configRows) != 2 {
		t.Fatalf("the table holds %d rows, want the configured one and the open one", len(f.p.configRows))
	}
	f.p.configRows[0].fields["value"] = "2"
	f.p.commitConfigField(f.p.compoCtx, 0)
	f.run()
	f.noToasts()
	if f.p.configError != "" {
		t.Fatalf("the change of an existing row was refused: %s", f.p.configError)
	}

	stored, err := api.GetDevice(ctx, deviceID)
	if err != nil {
		t.Fatalf("get the stored device: %v", err)
	}
	config := string(stored.Config)
	if !strings.Contains(config, `"value":2`) {
		t.Errorf("the change did not reach the server: %s", config)
	}
	if strings.Count(config, `"tag"`) != 1 {
		t.Errorf("the open row went with the change: %s", config)
	}
	if !f.p.addingConfigRow || len(f.p.configRows) != 2 {
		t.Errorf("the open row did not stay: adding %v, %d rows", f.p.addingConfigRow, len(f.p.configRows))
	}
}

// TestDevicesPage_ConfigRowAsksForTheTag: a row the "+" opened names no Tag
// yet, and its choice says so instead of showing the first Tag of the project
// as if it were chosen (task 66_2).
func TestDevicesPage_ConfigRowAsksForTheTag(t *testing.T) {
	p := &Project{}
	p.tags = p.tags.Merge(tagstate.Mark(0), []apiv0.TagResponse{
		{ID: uuid.New(), Name: "alpha", Type: "integer"},
	})
	p.configRows = []simConfigRow{{kind: "constant", fields: map[string]string{}}}
	p.addingConfigRow = true

	html := app.HTMLString(p.renderConfigRow(apiv0.DeviceResponse{ID: uuid.New(), Protocol: "simulation"}, 0))
	empty, first := strings.Index(html, "Choose a Tag"), strings.Index(html, "alpha")
	if empty < 0 {
		t.Fatalf("the empty row does not ask for its Tag: %s", html)
	}
	if first >= 0 && empty > first {
		t.Errorf("the empty choice stands after the project's first Tag: %s", html)
	}
}

// TestDevicesPage_ConfigReadOnly: a config the form cannot represent — an
// unknown pattern kind, another protocol's — is shown read-only as JSON and
// is never sent (task 66_2).
func TestDevicesPage_ConfigReadOnly(t *testing.T) {
	device := apiv0.DeviceResponse{
		ID:       uuid.New(),
		Name:     "strange",
		Protocol: "simulation",
		Config:   apiv0.JSONObject(`{"tags":[{"tag":"t","pattern":{"kind":"weird","value":1}}]}`),
	}
	p := &Project{}
	p.syncDeviceConfig(device)
	if p.configReadable {
		t.Fatal("an unknown pattern kind parsed as representable")
	}
	html := app.HTMLString(p.renderDeviceConfig(device))
	if !strings.Contains(html, `data-config-readonly="1"`) || !strings.Contains(html, "weird") {
		t.Errorf("the unreadable config is not the read-only JSON: %s", html)
	}
	if strings.Contains(html, "data-config-add") {
		t.Errorf("the read-only config offers to add a row: %s", html)
	}

	device.Protocol = "modbus"
	device.Config = apiv0.JSONObject(`{"address": "127.0.0.1"}`)
	p.syncDeviceConfig(device)
	html = app.HTMLString(p.renderDeviceConfig(device))
	if !strings.Contains(html, `data-config-readonly="1"`) {
		t.Errorf("another protocol's config is not read-only: %s", html)
	}
}

// TestDevicesPage_ConfigSupplierLink: the caption of a Tag this Device does
// not supply is a link to the Tags page with the Tag selected; the supplier
// itself is never changed by the form (task 66_2).
func TestDevicesPage_ConfigSupplierLink(t *testing.T) {
	url, api := newServer(t)
	thisID := createDevice(t, api, "this")
	otherID := createDevice(t, api, "other")
	ownTag := createTag(t, api, "own.tag", "integer")
	foreignTag := createTag(t, api, "foreign.tag", "integer")
	createTag(t, api, "peoples.tag", "integer")
	ctx := context.Background()
	for tagID, supplier := range map[uuid.UUID]uuid.UUID{ownTag: thisID, foreignTag: otherID} {
		found, err := api.GetTag(ctx, tagID)
		if err != nil {
			t.Fatalf("get the tag: %v", err)
		}
		if _, err := api.UpdateTagDefinition(ctx, tagID, apiv0.UpdateTagDefinitionRequest{
			Name: found.Name, Type: found.Type, Version: found.Version, SupplierDeviceID: &supplier,
		}); err != nil {
			t.Fatalf("supply the tag: %v", err)
		}
	}

	f := mount(t, url, api)
	f.run()
	f.p.loadTags(f.p.compoCtx)
	f.p.loadDevices(f.p.compoCtx)
	f.run()
	f.p.selectDevice(f.p.compoCtx, thisID)
	f.p.configRows = []simConfigRow{
		{tag: "own.tag", kind: "constant", fields: map[string]string{"value": "1"}},
		{tag: "foreign.tag", kind: "constant", fields: map[string]string{"value": "2"}},
		{tag: "peoples.tag", kind: "constant", fields: map[string]string{"value": "3"}},
	}
	device, _ := f.p.findDevice(thisID)
	html := app.HTMLString(f.p.renderDeviceConfig(device))
	if strings.Count(html, `data-config-supplier-link="1"`) != 2 {
		t.Errorf("want two supplier links — the other Device's and the people's —: %s", html)
	}
	if !strings.Contains(html, "supplied by this Device") || !strings.Contains(html, "supplied by other") {
		t.Errorf("the captions: %s", html)
	}

	f.p.openTagFromConfig(f.p.compoCtx, foreignTag)
	f.run()
	if f.p.screen != screenTags || f.p.selectedTagID != foreignTag {
		t.Errorf("the link opened %q with %v, want the Tags page with the Tag", f.p.screen, f.p.selectedTagID)
	}
}

// TestDevicesPage_TokenLifecycle: «No token» and Issue, the secret shown once
// and dropped with the window, Rotate and Revoke with their confirmations,
// and no Version of the Draft touched (task 66_2).
func TestDevicesPage_TokenLifecycle(t *testing.T) {
	url, api := newServer(t)
	deviceID := createDevice(t, api, "sim")
	f := mount(t, url, api)
	f.run()
	f.p.loadDevices(f.p.compoCtx)
	f.p.loadDeviceTokens(f.p.compoCtx)
	f.run()
	f.p.selectDevice(f.p.compoCtx, deviceID)
	f.run()

	device, _ := f.p.findDevice(deviceID)
	html := app.HTMLString(f.p.renderDeviceToken(device))
	if !strings.Contains(html, "No token") {
		t.Fatalf("a Device without a token does not say so: %s", html)
	}

	versionBefore := f.p.draftVersion()
	f.p.issueToken(f.p.compoCtx)
	f.run()
	f.noToasts()
	if f.p.tokenSecret == "" {
		t.Fatal("the Issue did not show the secret")
	}
	html = app.HTMLString(f.p.renderTokenSecret())
	if !strings.Contains(html, "It is not shown again") || !strings.Contains(html, f.p.tokenSecret) {
		t.Errorf("the secret window: %s", html)
	}
	secret := f.p.tokenSecret
	f.p.closeTokenSecret(f.p.compoCtx)
	f.run()
	if f.p.tokenSecret != "" {
		t.Error("the secret outlived its window")
	}
	html = app.HTMLString(f.p.renderTokenSecret())
	if strings.Contains(html, secret) {
		t.Error("the secret is still drawn after the window closed")
	}

	token, ok := f.p.deviceToken(deviceID)
	if !ok || token.Fingerprint == "" {
		t.Fatalf("the reread list has no token: %+v", f.p.deviceTokens)
	}
	if f.p.draftVersion() != versionBefore {
		t.Errorf("the Issue touched the Draft's Version: %d, then %d", versionBefore, f.p.draftVersion())
	}

	// Issue again: another tab already gave the Device a token — the server's
	// message, the list reread.
	f.p.issueToken(f.p.compoCtx)
	f.run()
	if problem := f.oneToast(); !strings.Contains(problem.Detail+problem.Title, "already has a token") {
		t.Errorf("the second Issue: %+v", problem)
	}

	// Rotate: the green confirmation, then the new secret once.
	f.p.startRotateToken(f.p.compoCtx)
	f.run()
	if !f.p.confirm.Open || f.p.confirm.Danger {
		t.Fatalf("the Rotate confirmation: %+v", f.p.confirm)
	}
	f.p.commitRotateToken(f.p.compoCtx, deviceID)
	f.run()
	f.noToasts()
	if f.p.tokenSecret == "" || f.p.tokenSecret == secret {
		t.Error("the Rotate did not show a new secret")
	}
	f.p.closeTokenSecret(f.p.compoCtx)
	rotated, _ := f.p.deviceToken(deviceID)
	if rotated.Fingerprint == token.Fingerprint {
		t.Error("the Rotate kept the fingerprint")
	}

	// Revoke: the red confirmation, then no token.
	f.p.startRevokeToken(f.p.compoCtx, deviceID)
	f.run()
	if !f.p.confirm.Open || !f.p.confirm.Danger {
		t.Fatalf("the Revoke confirmation: %+v", f.p.confirm)
	}
	f.p.commitRevokeToken(f.p.compoCtx, deviceID)
	f.run()
	f.noToasts()
	if _, ok := f.p.deviceToken(deviceID); ok {
		t.Error("the token outlived the Revoke")
	}
	if f.p.draftVersion() != versionBefore {
		t.Errorf("the token operations touched the Draft's Version: %d, then %d", versionBefore, f.p.draftVersion())
	}
}

// TestDevicesPage_DeleteNamesTheRule: the confirmation names the Tags the
// Device supplies, the rule and the token that stays; a 409 keeps the window
// open with the server's message, and the deleted Device's token joins the
// group «Device not in the Draft» (task 66_2).
func TestDevicesPage_DeleteNamesTheRule(t *testing.T) {
	url, api := newServer(t)
	ctx := context.Background()
	deviceID := createDevice(t, api, "victim")
	tagID := createTag(t, api, "speed", "integer")
	found, err := api.GetTag(ctx, tagID)
	if err != nil {
		t.Fatalf("get the tag: %v", err)
	}
	if _, err := api.UpdateTagDefinition(ctx, tagID, apiv0.UpdateTagDefinitionRequest{
		Name: found.Name, Type: found.Type, Version: found.Version, SupplierDeviceID: &deviceID,
	}); err != nil {
		t.Fatalf("supply the tag: %v", err)
	}
	if _, err := api.IssueDeviceToken(ctx, deviceID); err != nil {
		t.Fatalf("issue the token: %v", err)
	}

	f := mount(t, url, api)
	f.run()
	f.p.loadTags(f.p.compoCtx)
	f.p.loadDevices(f.p.compoCtx)
	f.p.loadDeviceTokens(f.p.compoCtx)
	f.run()
	f.p.selectDevice(f.p.compoCtx, deviceID)
	f.run()

	f.p.startDeleteDevice(f.p.compoCtx)
	f.run()
	if !f.p.confirm.Open || f.p.confirm.Name != "victim" {
		t.Fatalf("the confirmation: %+v", f.p.confirm)
	}
	for _, want := range []string{"speed", "not deleted", "Device Token stays"} {
		if !strings.Contains(f.p.confirm.Message, want) {
			t.Errorf("the window does not say %q: %q", want, f.p.confirm.Message)
		}
	}

	// The Device supplies a Tag: the server refuses, the window stays open
	// with its message.
	f.p.confirm.Value = "victim"
	f.p.commitDeleteDevice(f.p.compoCtx)
	f.run()
	f.noToasts()
	if !f.p.confirm.Open || !strings.Contains(f.p.confirm.Error, "still in use") {
		t.Fatalf("the refused deletion: open %v, error %q", f.p.confirm.Open, f.p.confirm.Error)
	}

	// The supplier removed, the deletion goes through: the selection is
	// reset, and the token joins the group «Device not in the Draft».
	if _, err := api.UpdateTagDefinition(ctx, tagID, apiv0.UpdateTagDefinitionRequest{
		Name: found.Name, Type: found.Type, Version: found.Version + 1,
	}); err != nil {
		t.Fatalf("unsupply the tag: %v", err)
	}
	// The write of the other tab raised the Draft's Version: the page rereads
	// it, as an event would make it.
	f.p.loadDraftState(f.p.compoCtx)
	f.p.loadDevices(f.p.compoCtx)
	f.run()
	f.p.commitDeleteDevice(f.p.compoCtx)
	f.run()
	f.noToasts()
	if f.p.confirm.Open || f.p.selectedDeviceID != uuid.Nil {
		t.Errorf("after the deletion: open %v, selected %v", f.p.confirm.Open, f.p.selectedDeviceID)
	}
	if _, err := api.GetDevice(ctx, deviceID); err == nil {
		t.Error("the Device outlived its deletion")
	}
	orphans := f.p.orphanTokens()
	if len(orphans) != 1 || orphans[0].DeviceID != deviceID {
		t.Fatalf("the orphan group: %+v", orphans)
	}
	f.p.commitRevokeToken(f.p.compoCtx, deviceID)
	f.run()
	f.noToasts()
	if len(f.p.orphanTokens()) != 0 {
		t.Error("the revoked token stayed in the group")
	}
}

// TestDevicesPage_DeleteKeepsTheWindowOnDraftConflict: a stale Version
// follows the general rule — the content and the stack reread —, the window
// open (task 66_2).
func TestDevicesPage_DeleteKeepsTheWindowOnDraftConflict(t *testing.T) {
	url, api := newServer(t)
	deviceID := createDevice(t, api, "victim")
	f := mount(t, url, api)
	f.run()
	f.p.loadDevices(f.p.compoCtx)
	f.run()
	f.p.selectDevice(f.p.compoCtx, deviceID)
	f.run()

	if _, err := api.CreateDevice(context.Background(), apiv0.CreateDeviceRequest{
		Name: "other-tab", Protocol: "simulation", Config: apiv0.JSONObject(`{}`),
	}); err != nil {
		t.Fatalf("bump the Draft: %v", err)
	}

	f.p.startDeleteDevice(f.p.compoCtx)
	f.run()
	f.p.confirm.Value = "victim"
	f.p.commitDeleteDevice(f.p.compoCtx)
	f.run()
	f.oneToast()
	if !f.p.confirm.Open || f.p.deletingDeviceID != deviceID {
		t.Errorf("the draft_conflict closed the window: open %v, deleting %v", f.p.confirm.Open, f.p.deletingDeviceID)
	}
}

// TestDevicesPage_PhonePanes: the list and the card are one pane at a time on
// a phone, and the panel's arrow closes the card to the list before the page
// to the scenes (task 66_2).
func TestDevicesPage_PhonePanes(t *testing.T) {
	url, api := newServer(t)
	deviceID := createDevice(t, api, "sim")
	f := mount(t, url, api)
	f.run()
	f.p.compact = true
	f.p.toggleDevices(f.p.compoCtx)
	f.run()

	if name := f.p.devicesScreenName(); name != devicesList {
		t.Errorf("the page opens on %q, want the list", name)
	}
	f.p.selectDevice(f.p.compoCtx, deviceID)
	f.run()
	if name := f.p.devicesScreenName(); name != devicesDetails {
		t.Errorf("choosing a device leaves the phone on %q", name)
	}
	if title := f.p.panelBackTitle(); title != "Back to the devices" {
		t.Errorf("the panel's arrow: %q", title)
	}

	f.p.closeScreen()
	f.run()
	if f.p.devicesScreen != devicesList || f.p.screen != screenDevices {
		t.Errorf("the panel's arrow: pane %q, screen %q", f.p.devicesScreen, f.p.screen)
	}
	f.p.closeScreen()
	f.run()
	if f.p.screen != screenScenes {
		t.Errorf("the second arrow left %q, want the scenes", f.p.screen)
	}
}

// TestDevicesPage_PanelNamesIt: the Devices button stands lit while the page
// is shown, and ScreenShown names the page and where it returns (task 66_2).
func TestDevicesPage_PanelNamesIt(t *testing.T) {
	f := startProject(t)
	f.run()

	f.p.toggleDevices(f.p.compoCtx)
	f.run()
	if screen, returnsTo := f.p.ScreenShown(); f.p.screen != screenDevices || screen != "Devices" || returnsTo != "the scenes" {
		t.Fatalf("the Devices button: screen %q, shown %q, returning to %q", f.p.screen, screen, returnsTo)
	}
	html := app.HTMLString(f.p.renderDeployBar())
	if got := strings.Count(html, "background:var(--accent-bg)"); got != 1 {
		t.Errorf("the panel lights %d buttons on the Devices page, want 1: %s", got, html)
	}
	if !strings.Contains(html, `aria-label="Close the Devices page"`) {
		t.Errorf("the button does not name the way back: %s", html)
	}

	f.p.toggleDevices(f.p.compoCtx)
	f.run()
	if screen, _ := f.p.ScreenShown(); f.p.screen != screenScenes || screen != "" {
		t.Errorf("the second press returned to %q, showing %q", f.p.screen, screen)
	}
}

// TestDevicesPage_ResyncRereadsTokens: the tokens have no events of their
// own; a resync of the project's stream is when the page learns what another
// tab did to them (task 66_2).
func TestDevicesPage_ResyncRereadsTokens(t *testing.T) {
	url, api := newServer(t)
	deviceID := createDevice(t, api, "sim")
	f := mount(t, url, api)
	f.run()
	f.p.toggleDevices(f.p.compoCtx)
	f.run()
	if len(f.p.deviceTokens) != 0 {
		t.Fatalf("the tokens before: %+v", f.p.deviceTokens)
	}

	if _, err := api.IssueDeviceToken(context.Background(), deviceID); err != nil {
		t.Fatalf("issue the token as another tab: %v", err)
	}
	f.event(apiv0.Event{Type: eventlog.EventProjectResync})
	if len(f.p.deviceTokens) != 1 || f.p.deviceTokens[0].DeviceID != deviceID {
		t.Errorf("the resync did not reread the tokens: %+v", f.p.deviceTokens)
	}
}

// TestDevicesPage_EventsRereadAndDropTheSelection: a device event rereads the
// list, the card picks up the fields it did not touch, and the disappearance
// of the selected Device resets the selection (task 66_2).
func TestDevicesPage_EventsRereadAndDropTheSelection(t *testing.T) {
	url, api := newServer(t)
	deviceID := createDevice(t, api, "sim")
	f := mount(t, url, api)
	f.run()
	f.p.loadDevices(f.p.compoCtx)
	f.run()
	f.p.selectDevice(f.p.compoCtx, deviceID)
	f.run()

	// A comment typed in the card is kept over a rename from another tab; the
	// name follows.
	ctx := context.Background()
	device, err := api.GetDevice(ctx, deviceID)
	if err != nil {
		t.Fatalf("get the device: %v", err)
	}
	f.p.deviceEdit.comment = "typed in the card"
	if _, err := api.UpdateDevice(ctx, deviceID, apiv0.UpdateDeviceRequest{
		Name: "sim-renamed", Comment: device.Comment, Protocol: "simulation", Config: device.Config,
		Version: device.Version,
	}); err != nil {
		t.Fatalf("rename as another tab: %v", err)
	}
	f.event(apiv0.Event{Type: apiv0.EventDeviceUpdated, ID: deviceID.String()})
	if f.p.deviceEdit.name != "sim-renamed" || f.p.deviceEdit.comment != "typed in the card" {
		t.Errorf("the card after the event: %+v", f.p.deviceEdit)
	}

	if _, err := api.DeleteDevice(ctx, deviceID, 0); err != nil {
		t.Fatalf("delete as another tab: %v", err)
	}
	f.event(apiv0.Event{Type: apiv0.EventDeviceDeleted, ID: deviceID.String()})
	if f.p.selectedDeviceID != uuid.Nil || f.p.devicesScreenName() != devicesList {
		t.Errorf("the deleted Device stayed selected: %v on pane %q", f.p.selectedDeviceID, f.p.devicesScreenName())
	}
	if html := app.HTMLString(f.p.Render()); strings.Contains(html, `data-device-properties="1"`) {
		t.Errorf("the card of the deleted Device is still drawn: %s", html)
	}
}
