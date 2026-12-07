package project

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/interface/ui/eventlog"
)

// createEnvironment arranges an Environment of the project through the API, as
// another user would.
func createEnvironment(t *testing.T, api *testAPI, name, comment string) uuid.UUID {
	t.Helper()
	created, err := api.CreateEnvironment(context.Background(), apiv0.CreateEnvironmentRequest{Name: name, Comment: comment})
	if err != nil {
		t.Fatalf("create the environment %q: %v", name, err)
	}
	return created.ID
}

// addPair arranges the pair (Environment, Device) with its parameters through
// the API, as another user would.
func addPair(t *testing.T, api *testAPI, environmentID, deviceID uuid.UUID, params string) {
	t.Helper()
	if _, err := api.PutEnvironmentDevice(context.Background(), environmentID, deviceID,
		apiv0.UpdateEnvironmentDeviceRequest{Params: apiv0.JSONObject(params)}); err != nil {
		t.Fatalf("add the pair: %v", err)
	}
}

// openEnvironmentsPage mounts a Project, opens the Environments page and runs
// what it started: the Environments and the Devices are read.
func openEnvironmentsPage(t *testing.T) *fixture {
	t.Helper()
	f := startProject(t)
	f.run()
	f.p.toggleEnvironments(f.p.compoCtx)
	f.run()
	return f
}

// TestEnvironmentsPage_SortsSelectsAndRenames: the list is by name without a
// letter case and without a handle, a click selects the Environment, and the
// card's name is edited in place (task 66_3).
func TestEnvironmentsPage_SortsSelectsAndRenames(t *testing.T) {
	url, api := newServer(t)
	beta := createEnvironment(t, api, "beta", "")
	alpha := createEnvironment(t, api, "Alpha", "the bench")
	createEnvironment(t, api, "gamma", "")
	deviceID := createDevice(t, api, "sim")
	addPair(t, api, alpha, deviceID, `{"address":"127.0.0.1:1502"}`)

	f := mount(t, url, api)
	f.run()
	f.p.loadEnvironments(f.p.compoCtx)
	f.p.loadDevices(f.p.compoCtx)
	f.run()

	shown := f.p.sortedEnvironments()
	if len(shown) != 3 || shown[0].ID != alpha || shown[1].ID != beta || shown[2].Name != "gamma" {
		names := []string{}
		for _, e := range shown {
			names = append(names, e.Name)
		}
		t.Fatalf("the list is %v, want Alpha, beta, gamma", names)
	}

	f.p.toggleEnvironments(f.p.compoCtx)
	f.run()
	html := app.HTMLString(f.p.Render())
	if !strings.Contains(html, `data-environment-row="`+alpha.String()+`"`) {
		t.Fatalf("the list does not show the environment: %s", html)
	}
	if strings.Contains(html, "data-environment-grip") {
		t.Errorf("the list has a drag handle: %s", html)
	}

	f.p.selectEnvironment(f.p.compoCtx, alpha)
	f.run()
	if f.p.selectedEnvironmentID != alpha || f.p.environmentsScreen != environmentsDetails {
		t.Fatalf("selected %v on pane %q", f.p.selectedEnvironmentID, f.p.environmentsScreen)
	}

	f.p.environmentEdit.name = "alpha-renamed"
	f.p.saveEnvironmentProperties(f.p.compoCtx)
	f.run()
	f.noToasts()

	stored, err := api.GetEnvironment(context.Background(), alpha)
	if err != nil {
		t.Fatalf("get the stored environment: %v", err)
	}
	if stored.Name != "alpha-renamed" || stored.Comment != "the bench" {
		t.Errorf("the stored environment: %+v", stored)
	}
}

// TestEnvironmentsPage_EmptyList: a project without Environments says so
// (task 66_3).
func TestEnvironmentsPage_EmptyList(t *testing.T) {
	f := openEnvironmentsPage(t)
	html := app.HTMLString(f.p.Render())
	if !strings.Contains(html, "No environments yet: create one to get started.") {
		t.Errorf("the empty list does not say itself: %s", html)
	}
}

// TestEnvironmentsPage_Creates: the form creates the Environment at the
// Draft's Version; the created Environment is selected and the form closed, the
// list reread (task 66_3).
func TestEnvironmentsPage_Creates(t *testing.T) {
	f := openEnvironmentsPage(t)

	f.p.startEnvironmentCreation(f.p.compoCtx)
	f.p.newEnvironmentName = "bench-2"
	f.p.newEnvironmentComment = "the second bench"
	f.p.createEnvironment(f.p.compoCtx)
	f.run()
	f.noToasts()

	if f.p.creatingEnvironment {
		t.Fatal("the form stayed open after the creation")
	}
	created, err := f.api.GetEnvironment(context.Background(), f.p.selectedEnvironmentID)
	if err != nil {
		t.Fatalf("get the created environment: %v", err)
	}
	if created.Name != "bench-2" || created.Comment != "the second bench" {
		t.Errorf("the created environment: %+v", created)
	}
	if f.p.environmentsScreen != environmentsDetails {
		t.Errorf("the created environment is not shown: pane %q", f.p.environmentsScreen)
	}
	html := app.HTMLString(f.p.renderEnvironmentsPage())
	if !strings.Contains(html, "No devices in this Environment.") {
		t.Errorf("the empty pair list does not say itself: %s", html)
	}
	if !strings.Contains(html, "holds 0 devices") {
		t.Errorf("the danger block does not count the pairs: %s", html)
	}
}

// TestEnvironmentsPage_CreateRefusals: the name taken lands under the name, a
// stale Version follows the general rule — the content and the stack reread,
// the text kept (task 66_3).
func TestEnvironmentsPage_CreateRefusals(t *testing.T) {
	url, api := newServer(t)
	createEnvironment(t, api, "dup", "")
	f := mount(t, url, api)
	f.run()
	f.p.toggleEnvironments(f.p.compoCtx)
	f.run()

	f.p.startEnvironmentCreation(f.p.compoCtx)
	f.p.newEnvironmentName = "dup"
	f.p.createEnvironment(f.p.compoCtx)
	f.run()
	f.noToasts()
	if !strings.Contains(f.p.newEnvironmentNameError, "already taken") {
		t.Errorf("the name refusal: %q", f.p.newEnvironmentNameError)
	}
	if !f.p.creatingEnvironment || f.p.newEnvironmentName != "dup" {
		t.Errorf("the form lost its text: creating %v, name %q", f.p.creatingEnvironment, f.p.newEnvironmentName)
	}

	// A write of another tab makes the form's Version stale.
	if _, err := api.CreateDevice(context.Background(), apiv0.CreateDeviceRequest{
		Name: "other-tab", Protocol: "simulation", Config: apiv0.JSONObject(`{}`),
	}); err != nil {
		t.Fatalf("bump the Draft: %v", err)
	}
	f.p.newEnvironmentName = "after-conflict"
	f.p.createEnvironment(f.p.compoCtx)
	f.run()
	f.oneToast()
	if !f.p.creatingEnvironment || f.p.newEnvironmentName != "after-conflict" {
		t.Errorf("the draft_conflict lost the text: creating %v, name %q", f.p.creatingEnvironment, f.p.newEnvironmentName)
	}

	// The Version is reread: the retry goes through.
	f.p.createEnvironment(f.p.compoCtx)
	f.run()
	f.noToasts()
	if f.p.creatingEnvironment {
		t.Error("the retry after the reread did not create the Environment")
	}
}

// TestEnvironmentsPage_EditsTheCard: the name and the comment write in one PUT
// at the Draft's Version, and an unchanged card sends nothing (task 66_3).
func TestEnvironmentsPage_EditsTheCard(t *testing.T) {
	url, api := newServer(t)
	environmentID := createEnvironment(t, api, "bench", "")
	f := mount(t, url, api)
	f.run()
	f.p.loadEnvironments(f.p.compoCtx)
	f.run()
	f.p.selectEnvironment(f.p.compoCtx, environmentID)
	f.run()

	before, err := api.GetEnvironment(context.Background(), environmentID)
	if err != nil {
		t.Fatalf("get the environment: %v", err)
	}
	f.p.saveEnvironmentProperties(f.p.compoCtx)
	f.run()
	afterNoChange, err := api.GetEnvironment(context.Background(), environmentID)
	if err != nil {
		t.Fatalf("get the environment again: %v", err)
	}
	if afterNoChange.Version != before.Version {
		t.Errorf("an unchanged card raised the Version: %d, then %d", before.Version, afterNoChange.Version)
	}

	f.p.environmentEdit.name = "bench-renamed"
	f.p.environmentEdit.comment = "the bench devices"
	f.p.saveEnvironmentProperties(f.p.compoCtx)
	f.run()
	f.noToasts()

	stored, err := api.GetEnvironment(context.Background(), environmentID)
	if err != nil {
		t.Fatalf("get the stored environment: %v", err)
	}
	if stored.Name != "bench-renamed" || stored.Comment != "the bench devices" {
		t.Errorf("the stored environment: %+v", stored)
	}

	// The server's refusal lands under the field, the text kept.
	f.p.loadEnvironments(f.p.compoCtx)
	f.run()
	f.p.environmentEdit.name = ""
	f.p.saveEnvironmentProperties(f.p.compoCtx)
	f.run()
	f.noToasts()
	if f.p.environmentEditError == "" {
		t.Error("the refusal of an empty name did not land under the field")
	}
	if f.p.environmentEdit.name != "" {
		t.Errorf("the refusal lost the text: name %q", f.p.environmentEdit.name)
	}
}

// TestEnvironmentsPage_PairsLoadForTheSelected: the pairs are read for the
// Environment chosen; an answer for another one is dropped and the read
// repeated (task 66_3).
func TestEnvironmentsPage_PairsLoadForTheSelected(t *testing.T) {
	url, api := newServer(t)
	sim := createDevice(t, api, "sim")
	gateway := createDevice(t, api, "gateway")
	bench := createEnvironment(t, api, "bench", "")
	lab := createEnvironment(t, api, "lab", "")
	addPair(t, api, bench, sim, `{"address":"127.0.0.1:1502"}`)
	addPair(t, api, lab, gateway, `{"address":"127.0.0.1:1503"}`)

	f := mount(t, url, api)
	f.run()
	f.p.loadEnvironments(f.p.compoCtx)
	f.p.loadDevices(f.p.compoCtx)
	f.run()

	f.p.selectEnvironment(f.p.compoCtx, bench)
	f.run()
	if len(f.p.environmentDevices) != 1 || f.p.environmentDevices[0].DeviceID != sim {
		t.Fatalf("the pairs of bench: %+v", f.p.environmentDevices)
	}

	// Another Environment chosen before the answer arrives: its pairs are the
	// ones shown, not the first one's.
	f.p.selectEnvironment(f.p.compoCtx, bench)
	f.p.selectEnvironment(f.p.compoCtx, lab)
	f.run()
	if len(f.p.environmentDevices) != 1 || f.p.environmentDevices[0].DeviceID != gateway {
		t.Errorf("the pairs of lab: %+v", f.p.environmentDevices)
	}

	// A response of another Environment is dropped by the setter too.
	f.p.setEnvironmentDevices(bench, 0, []apiv0.EnvironmentDeviceResponse{{EnvironmentID: bench, DeviceID: sim}})
	if len(f.p.environmentDevices) != 1 || f.p.environmentDevices[0].DeviceID != gateway {
		t.Errorf("an answer of bench replaced the pairs of lab: %+v", f.p.environmentDevices)
	}

	// The row names the Device, not its ID, and says its protocol.
	html := app.HTMLString(f.p.renderEnvironmentsPage())
	if !strings.Contains(html, "gateway") || !strings.Contains(html, "simulation") {
		t.Errorf("the pair row does not name its Device: %s", html)
	}
}

// TestEnvironmentsPage_AddsPair: the "+" offers the Devices the Environment does
// not hold, and its tick adds the pair with empty parameters (task 66_3).
func TestEnvironmentsPage_AddsPair(t *testing.T) {
	url, api := newServer(t)
	environmentID := createEnvironment(t, api, "bench", "")
	sim := createDevice(t, api, "sim")

	f := mount(t, url, api)
	f.run()
	f.p.loadEnvironments(f.p.compoCtx)
	f.p.loadDevices(f.p.compoCtx)
	f.run()
	f.p.selectEnvironment(f.p.compoCtx, environmentID)
	f.run()

	f.p.startAddEnvironmentDevice(f.p.compoCtx)
	f.run()
	if !f.p.addingEnvironmentDevice || f.p.environmentPairDevice() != sim {
		t.Fatalf("the row adds %v, open %v", f.p.environmentPairDevice(), f.p.addingEnvironmentDevice)
	}
	html := app.HTMLString(f.p.renderEnvironmentsPage())
	if !strings.Contains(html, `data-pair-add-row="1"`) || !strings.Contains(html, "sim") {
		t.Errorf("the row does not offer the Device: %s", html)
	}

	f.p.commitAddEnvironmentDevice(f.p.compoCtx)
	f.run()
	f.noToasts()
	if f.p.addingEnvironmentDevice {
		t.Error("the row stayed open after the addition")
	}
	pairs, err := api.ListEnvironmentDevices(context.Background(), environmentID)
	if err != nil {
		t.Fatalf("list the pairs: %v", err)
	}
	if len(pairs) != 1 || pairs[0].DeviceID != sim || string(pairs[0].Params) != "{}" {
		t.Errorf("the stored pairs: %+v", pairs)
	}

	// Every Device held: the "+" is off and no row opens.
	last := createDevice(t, api, "last")
	addPair(t, api, environmentID, last, `{}`)
	f.p.loadEnvironmentDevices(f.p.compoCtx)
	f.p.loadDevices(f.p.compoCtx)
	f.run()
	if free := f.p.freeDevices(); len(free) != 0 {
		t.Fatalf("the free Devices: %+v", free)
	}
	html = app.HTMLString(f.p.renderEnvironmentsPage())
	start := strings.Index(html, "data-environment-device-add")
	if start < 0 {
		t.Fatalf("the \"+\" is gone: %s", html)
	}
	from := start - 80
	if from < 0 {
		from = 0
	}
	button := html[from:]
	if len(button) > 700 {
		button = button[:700]
	}
	if !strings.Contains(button, "disabled") {
		t.Errorf("the \"+\" is enabled with no free Device: %s", button)
	}
}

// TestEnvironmentsPage_WaitsForThePairs: before the pair list answers every
// Device looks free, so no row opens — adding a Device the Environment holds
// would overwrite its parameters (task 66_3).
func TestEnvironmentsPage_WaitsForThePairs(t *testing.T) {
	url, api := newServer(t)
	environmentID := createEnvironment(t, api, "bench", "")
	sim := createDevice(t, api, "sim")
	addPair(t, api, environmentID, sim, `{"address":"127.0.0.1:1502"}`)

	f := mount(t, url, api)
	f.run()
	f.p.loadEnvironments(f.p.compoCtx)
	f.p.loadDevices(f.p.compoCtx)
	f.run()
	f.p.selectedEnvironmentID = environmentID
	f.p.environmentsScreen = environmentsDetails

	f.p.startAddEnvironmentDevice(f.p.compoCtx)
	f.run()
	if f.p.addingEnvironmentDevice {
		t.Fatal("the row opened before the pairs answered")
	}
	html := app.HTMLString(f.p.renderEnvironmentsPage())
	start := strings.Index(html, "data-environment-device-add")
	if start < 0 {
		t.Fatalf("the \"+\" is gone: %s", html)
	}
	from := start - 80
	if from < 0 {
		from = 0
	}
	button := html[from:]
	if len(button) > 700 {
		button = button[:700]
	}
	if !strings.Contains(button, "disabled") {
		t.Errorf("the \"+\" is enabled while the pairs are unknown: %s", button)
	}

	// The pair list answers: the Environment holds sim, so no row opens and
	// the parameters it had are untouched.
	f.p.loadEnvironmentDevices(f.p.compoCtx)
	f.run()
	if !f.p.environmentDevicesLoaded || len(f.p.freeDevices()) != 0 {
		t.Fatalf("the pairs: loaded %v, free %+v", f.p.environmentDevicesLoaded, f.p.freeDevices())
	}
	pairs, err := api.ListEnvironmentDevices(context.Background(), environmentID)
	if err != nil || len(pairs) != 1 || string(pairs[0].Params) != `{"address":"127.0.0.1:1502"}` {
		t.Errorf("the pair changed: %+v, %v", pairs, err)
	}
}

// TestEnvironmentsPage_PairParams: the parameters are JSON read until the
// pencil, the blur sends the text as it was typed, and a 400 is shown under the
// field with the text kept; Esc and the cross return the server's text
// (task 66_3).
func TestEnvironmentsPage_PairParams(t *testing.T) {
	url, api := newServer(t)
	environmentID := createEnvironment(t, api, "bench", "")
	deviceID := createDevice(t, api, "sim")
	addPair(t, api, environmentID, deviceID, `{"address":"127.0.0.1:1502"}`)

	f := mount(t, url, api)
	f.run()
	f.p.loadEnvironments(f.p.compoCtx)
	f.p.loadDevices(f.p.compoCtx)
	f.run()
	f.p.selectEnvironment(f.p.compoCtx, environmentID)
	f.run()

	html := app.HTMLString(f.p.renderEnvironmentsPage())
	if !strings.Contains(html, "127.0.0.1:1502") || !strings.Contains(html, "data-pair-params-edit") {
		t.Errorf("the parameters are not read-only JSON with a pencil: %s", html)
	}

	f.p.startEditingPairParams(f.p.compoCtx, deviceID)
	f.run()
	if f.p.pairEditDeviceID != deviceID || f.p.pairParamsText != `{"address":"127.0.0.1:1502"}` {
		t.Fatalf("the open editor: pair %v, text %q", f.p.pairEditDeviceID, f.p.pairParamsText)
	}
	f.p.pairParamsText = `{"address":"10.0.0.1:1502"}`
	f.p.commitPairParams(f.p.compoCtx)
	f.run()
	f.noToasts()
	if f.p.pairEditDeviceID != uuid.Nil {
		t.Error("the editor stayed open after the write")
	}
	stored, err := api.ListEnvironmentDevices(context.Background(), environmentID)
	if err != nil {
		t.Fatalf("list the pairs: %v", err)
	}
	if len(stored) != 1 || string(stored[0].Params) != `{"address":"10.0.0.1:1502"}` {
		t.Errorf("the stored parameters: %+v", stored)
	}

	// Valid JSON that is not an object: the server refuses with a 400, the
	// text and the editor kept.
	f.p.startEditingPairParams(f.p.compoCtx, deviceID)
	f.p.pairParamsText = `[1,2]`
	f.p.commitPairParams(f.p.compoCtx)
	f.run()
	f.noToasts()
	if f.p.pairParamsError == "" || !strings.Contains(f.p.pairParamsError, "object") {
		t.Errorf("the refusal: %q", f.p.pairParamsError)
	}
	if f.p.pairEditDeviceID != deviceID || f.p.pairParamsText != `[1,2]` {
		t.Errorf("the refusal lost the text: pair %v, text %q", f.p.pairEditDeviceID, f.p.pairParamsText)
	}
	html = app.HTMLString(f.p.renderEnvironmentsPage())
	if !strings.Contains(html, `data-pair-params-error`) {
		t.Errorf("the refusal is not under the field: %s", html)
	}
	if got := strings.Count(html, `data-pair-params-error`); got != 1 {
		t.Errorf("the refusal is drawn %d times, want the edited pair alone: %s", got, html)
	}

	// Text that is not JSON at all reaches the server too: the server refuses
	// it, not the client's encoder (task 66_3).
	f.p.pairParamsText = `{"address":`
	f.p.commitPairParams(f.p.compoCtx)
	f.run()
	f.noToasts()
	if f.p.pairParamsError == "" || strings.Contains(f.p.pairParamsError, "cannot encode") {
		t.Errorf("the malformed text: %q, want the server's refusal", f.p.pairParamsError)
	}
	if f.p.pairEditDeviceID != deviceID || f.p.pairParamsText != `{"address":` {
		t.Errorf("the malformed text lost: pair %v, text %q", f.p.pairEditDeviceID, f.p.pairParamsText)
	}

	// The corrected text goes through.
	f.p.pairParamsText = `{"address":"127.0.0.1:1504"}`
	f.p.commitPairParams(f.p.compoCtx)
	f.run()
	f.noToasts()
	if f.p.pairEditDeviceID != uuid.Nil || f.p.pairParamsError != "" {
		t.Errorf("the corrected text: pair %v, error %q", f.p.pairEditDeviceID, f.p.pairParamsError)
	}

	// Esc and the cross drop the typed text and return the server's.
	f.p.startEditingPairParams(f.p.compoCtx, deviceID)
	f.p.pairParamsText = `{"address":"typed"}`
	f.p.cancelPairParams(f.p.compoCtx)
	f.run()
	pair, ok := f.p.environmentDevice(deviceID)
	if !ok || f.p.pairEditDeviceID != uuid.Nil || f.p.pairParamsText != string(pair.Params) {
		t.Errorf("the dropped edit: pair %v, text %q, server %q", f.p.pairEditDeviceID, f.p.pairParamsText, string(pair.Params))
	}
}

// TestEnvironmentsPage_RemovesPair: the trash of a pair asks a yes or no and
// the pair goes at the Draft's Version (task 66_3).
func TestEnvironmentsPage_RemovesPair(t *testing.T) {
	url, api := newServer(t)
	environmentID := createEnvironment(t, api, "bench", "")
	deviceID := createDevice(t, api, "sim")
	addPair(t, api, environmentID, deviceID, `{"address":"127.0.0.1:1502"}`)

	f := mount(t, url, api)
	f.run()
	f.p.loadEnvironments(f.p.compoCtx)
	f.p.loadDevices(f.p.compoCtx)
	f.run()
	f.p.selectEnvironment(f.p.compoCtx, environmentID)
	f.run()

	f.p.startRemoveEnvironmentDevice(f.p.compoCtx, deviceID)
	f.run()
	if !f.p.confirm.Open || f.p.confirm.Name != "" || !strings.Contains(f.p.confirm.Title, "sim") {
		t.Fatalf("the confirmation: %+v", f.p.confirm)
	}
	f.p.commitRemoveEnvironmentDevice(f.p.compoCtx, environmentID, deviceID)
	f.run()
	f.noToasts()
	if len(f.p.environmentDevices) != 0 {
		t.Errorf("the pair stayed: %+v", f.p.environmentDevices)
	}
	pairs, err := api.ListEnvironmentDevices(context.Background(), environmentID)
	if err != nil {
		t.Fatalf("list the pairs: %v", err)
	}
	if len(pairs) != 0 {
		t.Errorf("the stored pairs: %+v", pairs)
	}
}

// TestEnvironmentsPage_DeleteNamesThePairs: the window names the rule and how
// many pairs the Environment holds; a 409 keeps it open with the server's
// message, and the deletion goes through once the pairs are gone (task 66_3).
func TestEnvironmentsPage_DeleteNamesThePairs(t *testing.T) {
	url, api := newServer(t)
	environmentID := createEnvironment(t, api, "victim", "")
	deviceID := createDevice(t, api, "sim")
	addPair(t, api, environmentID, deviceID, `{}`)

	f := mount(t, url, api)
	f.run()
	f.p.loadEnvironments(f.p.compoCtx)
	f.p.loadDevices(f.p.compoCtx)
	f.run()
	f.p.selectEnvironment(f.p.compoCtx, environmentID)
	f.run()

	f.p.startDeleteEnvironment(f.p.compoCtx)
	f.run()
	if !f.p.confirm.Open || f.p.confirm.Name != "victim" {
		t.Fatalf("the confirmation: %+v", f.p.confirm)
	}
	for _, want := range []string{"1 device", "remove its pairs"} {
		if !strings.Contains(f.p.confirm.Message, want) {
			t.Errorf("the window does not say %q: %q", want, f.p.confirm.Message)
		}
	}

	// The Environment still holds a Device: the server refuses, the window
	// stays open with its message.
	f.p.confirm.Value = "victim"
	f.p.commitDeleteEnvironment(f.p.compoCtx)
	f.run()
	f.noToasts()
	if !f.p.confirm.Open || f.p.confirm.Error == "" {
		t.Fatalf("the refused deletion: open %v, error %q", f.p.confirm.Open, f.p.confirm.Error)
	}
	if _, err := api.GetEnvironment(context.Background(), environmentID); err != nil {
		t.Fatalf("the refused Environment went: %v", err)
	}

	// The pair removed, the deletion goes through: the selection resets and
	// the list is reread.
	if _, err := api.DeleteEnvironmentDevice(context.Background(), environmentID, deviceID, 0); err != nil {
		t.Fatalf("remove the pair: %v", err)
	}
	f.p.loadDraftState(f.p.compoCtx)
	f.p.loadEnvironments(f.p.compoCtx)
	f.run()
	f.p.commitDeleteEnvironment(f.p.compoCtx)
	f.run()
	f.noToasts()
	if f.p.confirm.Open || f.p.selectedEnvironmentID != uuid.Nil {
		t.Errorf("after the deletion: open %v, selected %v", f.p.confirm.Open, f.p.selectedEnvironmentID)
	}
	if _, err := api.GetEnvironment(context.Background(), environmentID); err == nil {
		t.Error("the Environment outlived its deletion")
	}
}

// TestEnvironmentsPage_DeleteCountFollowsThePairs: the window names how many
// pairs the Environment holds even when they answered after it opened
// (task 66_3).
func TestEnvironmentsPage_DeleteCountFollowsThePairs(t *testing.T) {
	url, api := newServer(t)
	environmentID := createEnvironment(t, api, "victim", "")
	deviceID := createDevice(t, api, "sim")
	addPair(t, api, environmentID, deviceID, `{}`)

	f := mount(t, url, api)
	f.run()
	f.p.loadEnvironments(f.p.compoCtx)
	f.p.loadDevices(f.p.compoCtx)
	f.run()
	f.p.selectedEnvironmentID = environmentID
	f.p.environmentsScreen = environmentsDetails

	// The window opens before the pair list answered: the rule alone.
	f.p.startDeleteEnvironment(f.p.compoCtx)
	f.run()
	if !f.p.confirm.Open || strings.Contains(f.p.confirm.Message, "This Environment holds") {
		t.Fatalf("the window before the pairs: open %v, message %q", f.p.confirm.Open, f.p.confirm.Message)
	}
	f.p.loadEnvironmentDevices(f.p.compoCtx)
	f.run()
	html := app.HTMLString(f.p.renderConfirm())
	if !strings.Contains(html, "holds 1 device") {
		t.Errorf("the window does not name the pair once it answers: %s", html)
	}
}

// TestEnvironmentsPage_DeleteKeepsTheWindowOnDraftConflict: a stale Version
// follows the general rule — the content and the stack reread —, the window
// open (task 66_3).
func TestEnvironmentsPage_DeleteKeepsTheWindowOnDraftConflict(t *testing.T) {
	url, api := newServer(t)
	environmentID := createEnvironment(t, api, "victim", "")
	f := mount(t, url, api)
	f.run()
	f.p.loadEnvironments(f.p.compoCtx)
	f.run()
	f.p.selectEnvironment(f.p.compoCtx, environmentID)
	f.run()

	if _, err := api.CreateEnvironment(context.Background(), apiv0.CreateEnvironmentRequest{Name: "other-tab"}); err != nil {
		t.Fatalf("bump the Draft: %v", err)
	}

	f.p.startDeleteEnvironment(f.p.compoCtx)
	f.run()
	f.p.confirm.Value = "victim"
	f.p.commitDeleteEnvironment(f.p.compoCtx)
	f.run()
	f.oneToast()
	if !f.p.confirm.Open || f.p.deletingEnvironmentID != environmentID {
		t.Errorf("the draft_conflict closed the window: open %v, deleting %v", f.p.confirm.Open, f.p.deletingEnvironmentID)
	}
}

// TestEnvironmentsPage_PhonePanes: the list and the card are one pane at a time
// on a phone, and the panel's arrow closes the card to the list before the page
// to the scenes (task 66_3).
func TestEnvironmentsPage_PhonePanes(t *testing.T) {
	url, api := newServer(t)
	environmentID := createEnvironment(t, api, "bench", "")
	f := mount(t, url, api)
	f.run()
	f.p.compact = true
	f.p.toggleEnvironments(f.p.compoCtx)
	f.run()

	if name := f.p.environmentsScreenName(); name != environmentsList {
		t.Errorf("the page opens on %q, want the list", name)
	}
	f.p.selectEnvironment(f.p.compoCtx, environmentID)
	f.run()
	if name := f.p.environmentsScreenName(); name != environmentsDetails {
		t.Errorf("choosing an environment leaves the phone on %q", name)
	}
	if title := f.p.panelBackTitle(); title != "Back to the environments" {
		t.Errorf("the panel's arrow: %q", title)
	}

	f.p.closeScreen()
	f.run()
	if f.p.environmentsScreen != environmentsList || f.p.screen != screenEnvironments {
		t.Errorf("the panel's arrow: pane %q, screen %q", f.p.environmentsScreen, f.p.screen)
	}
	f.p.closeScreen()
	f.run()
	if f.p.screen != screenScenes {
		t.Errorf("the second arrow left %q, want the scenes", f.p.screen)
	}
}

// TestEnvironmentsPage_PanelNamesIt: the Environments button stands after the
// Devices and is lit while the page is shown, and ScreenShown names the page
// and where it returns (task 66_3).
func TestEnvironmentsPage_PanelNamesIt(t *testing.T) {
	f := startProject(t)
	f.run()

	html := app.HTMLString(f.p.renderDeployBar())
	devices := strings.Index(html, `title="The Devices of the project"`)
	environments := strings.Index(html, `title="The Environments of the project"`)
	scenes := strings.Index(html, `title="The scenes of the project"`)
	if devices < 0 || environments < 0 || scenes < 0 || !(devices < environments && environments < scenes) {
		t.Errorf("the panel's order: devices %d, environments %d, scenes %d", devices, environments, scenes)
	}

	f.p.toggleEnvironments(f.p.compoCtx)
	f.run()
	if screen, returnsTo := f.p.ScreenShown(); f.p.screen != screenEnvironments || screen != "Environments" || returnsTo != "the scenes" {
		t.Fatalf("the Environments button: screen %q, shown %q, returning to %q", f.p.screen, screen, returnsTo)
	}
	html = app.HTMLString(f.p.renderDeployBar())
	if got := strings.Count(html, "background:var(--accent-bg)"); got != 1 {
		t.Errorf("the panel lights %d buttons on the Environments page, want 1: %s", got, html)
	}
	if !strings.Contains(html, `aria-label="Close the Environments page"`) {
		t.Errorf("the button does not name the way back: %s", html)
	}

	f.p.toggleEnvironments(f.p.compoCtx)
	f.run()
	if screen, _ := f.p.ScreenShown(); f.p.screen != screenScenes || screen != "" {
		t.Errorf("the second press returned to %q, showing %q", f.p.screen, screen)
	}
}

// TestEnvironmentsPage_Events: an Environment event rereads the list, a pair
// event rereads the pairs of the Environment it names, a resync rereads both,
// and a Device event changes the name in the pair row (task 66_3).
func TestEnvironmentsPage_Events(t *testing.T) {
	url, api := newServer(t)
	environmentID := createEnvironment(t, api, "bench", "")
	deviceID := createDevice(t, api, "sim")
	f := mount(t, url, api)
	f.run()
	f.p.toggleEnvironments(f.p.compoCtx)
	f.run()

	// environment_created rereads the list.
	other := createEnvironment(t, api, "lab", "")
	f.event(apiv0.Event{Type: apiv0.EventEnvironmentCreated, ID: other.String()})
	f.noToasts()
	if _, ok := f.p.findEnvironment(other); !ok {
		t.Errorf("the list after environment_created: %+v", f.p.environments)
	}

	// environment_device_created rereads the pairs of the Environment named.
	f.p.selectEnvironment(f.p.compoCtx, environmentID)
	f.run()
	if len(f.p.environmentDevices) != 0 {
		t.Fatalf("the pairs before: %+v", f.p.environmentDevices)
	}
	addPair(t, api, environmentID, deviceID, `{"address":"127.0.0.1:1502"}`)
	f.event(apiv0.Event{
		Type: apiv0.EventEnvironmentDeviceCreated,
		ID:   environmentID.String(), EnvironmentID: environmentID.String(), DeviceID: deviceID.String(),
	})
	f.noToasts()
	if len(f.p.environmentDevices) != 1 || f.p.environmentDevices[0].DeviceID != deviceID {
		t.Errorf("the pairs after environment_device_created: %+v", f.p.environmentDevices)
	}

	// device_updated: the row takes the new name from the Devices list.
	stored, err := api.GetDevice(context.Background(), deviceID)
	if err != nil {
		t.Fatalf("get the device: %v", err)
	}
	if _, err := api.UpdateDevice(context.Background(), deviceID, apiv0.UpdateDeviceRequest{
		Name: "sim-renamed", Comment: stored.Comment, Protocol: "simulation", Config: stored.Config,
		Version: stored.Version,
	}); err != nil {
		t.Fatalf("rename as another tab: %v", err)
	}
	f.event(apiv0.Event{Type: apiv0.EventDeviceUpdated, ID: deviceID.String()})
	f.noToasts()
	html := app.HTMLString(f.p.Render())
	if !strings.Contains(html, "sim-renamed") {
		t.Errorf("the pair row kept the old name: %s", html)
	}

	// A resync rereads the Environments and the pairs shown.
	other2 := createEnvironment(t, api, "cell", "")
	addPair(t, api, environmentID, createDevice(t, api, "gateway"), `{}`)
	f.event(apiv0.Event{Type: eventlog.EventProjectResync})
	f.noToasts()
	if _, ok := f.p.findEnvironment(other2); !ok {
		t.Errorf("the list after the resync: %+v", f.p.environments)
	}
	if len(f.p.environmentDevices) != 2 {
		t.Errorf("the pairs after the resync: %+v", f.p.environmentDevices)
	}
}
