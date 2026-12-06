package restapi

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	"github.com/kipitix/growscada/internal/server/application"
	"github.com/kipitix/growscada/internal/server/application/appdto"
	runtimeapp "github.com/kipitix/growscada/internal/server/application/runtime"
)

// Conversions between the server API contract (apiv0) and the application
// layer's DTOs.

func newProjectResponse(p appdto.Project) apiv0.ProjectResponse {
	return apiv0.ProjectResponse{
		ID:                p.ID,
		Name:              p.Name,
		Description:       p.Description,
		Version:           p.Version,
		HasUnsavedChanges: p.HasUnsavedChanges,
	}
}

func newGetProjectsResponse(list []appdto.ProjectList) apiv0.GetProjectsResponse {
	items := make([]apiv0.ProjectListResponse, len(list))
	for i, p := range list {
		items[i] = apiv0.ProjectListResponse{ID: p.ID, Name: p.Name, Description: p.Description, Version: p.Version, HasUnsavedChanges: p.HasUnsavedChanges}
	}
	return apiv0.GetProjectsResponse{Projects: items}
}

func newGetProjectsDetailResponse(list []appdto.Project) apiv0.GetProjectsResponse {
	items := make([]apiv0.ProjectListResponse, len(list))
	for i, p := range list {
		items[i] = apiv0.ProjectListResponse{ID: p.ID, Name: p.Name, Description: p.Description, Version: p.Version, HasUnsavedChanges: p.HasUnsavedChanges}
	}
	return apiv0.GetProjectsResponse{Projects: items}
}

// newDraftStateResponse converts the state of a Draft: its Version and whether
// it holds changes its last saved state does not (task 74).
func newDraftStateResponse(state appdto.DraftState) apiv0.DraftStateResponse {
	return apiv0.DraftStateResponse{Version: state.Version, HasUnsavedChanges: state.HasUnsavedChanges}
}

// newTagResponse converts an app-level Tag DTO to an apiv0.TagResponse DTO.
func newTagResponse(t appdto.Tag) apiv0.TagResponse {
	return apiv0.TagResponse{
		ID:               t.ID,
		Name:             t.Name,
		Description:      t.Description,
		Type:             t.Type,
		SupplierDeviceID: t.SupplierDeviceID,
		Value:            t.Value,
		Quality:          t.Quality,
		Version:          t.Version,
		Seq:              t.Seq,
		WrittenAt:        writtenAt(t.WrittenAt),
	}
}

// newTagStateResponse converts the Runtime node's Tag state DTO, its
// definition's copy included, to an apiv0.TagResponse DTO.
func newTagStateResponse(s runtimeapp.TagState) apiv0.TagResponse {
	return apiv0.TagResponse{
		ID:               s.ID,
		Name:             s.Name,
		Description:      s.Description,
		Type:             s.Type,
		SupplierDeviceID: s.SupplierDeviceID,
		Value:            s.Value,
		Quality:          s.Quality,
		Version:          s.Version,
		Seq:              s.Seq,
		WrittenAt:        writtenAt(s.WrittenAt),
	}
}

// newGetTagsResponse converts an app-level TagList DTO to an apiv0.GetTagsResponse DTO.
func newGetTagsResponse(list []appdto.Tag) apiv0.GetTagsResponse {
	tags := make([]apiv0.TagResponse, len(list))
	for i, t := range list {
		tags[i] = newTagResponse(t)
	}
	return apiv0.GetTagsResponse{Tags: tags}
}

// newCreateTagResponse converts an app-level Tag DTO to an apiv0.CreateTagResponse DTO.
func newCreateTagResponse(t appdto.Tag) apiv0.CreateTagResponse {
	return apiv0.CreateTagResponse{ID: t.ID}
}

// newUpdateTagResponse converts the written Tag state to an apiv0.UpdateTagResponse DTO.
func newUpdateTagResponse(s runtimeapp.TagState) apiv0.UpdateTagResponse {
	return apiv0.UpdateTagResponse{Seq: s.Seq, WrittenAt: writtenAt(s.WrittenAt)}
}

// newCreateTagInput converts an apiv0.CreateTagRequest DTO to an app-level CreateTagInput DTO.
func newCreateTagInput(r apiv0.CreateTagRequest) appdto.CreateTagInput {
	return appdto.CreateTagInput{
		Name:             r.Name,
		Description:      r.Description,
		Type:             r.Type,
		SupplierDeviceID: r.SupplierDeviceID,
		Version:          r.Version,
	}
}

// newUpdateTagDefinitionInput converts an apiv0.UpdateTagDefinitionRequest DTO
// to an app-level UpdateTagInput DTO (task 102).
func newUpdateTagDefinitionInput(r apiv0.UpdateTagDefinitionRequest) appdto.UpdateTagInput {
	return appdto.UpdateTagInput{
		Name:             r.Name,
		Description:      r.Description,
		Type:             r.Type,
		SupplierDeviceID: r.SupplierDeviceID,
		Version:          r.Version,
	}
}

// newUpdateTagDefinitionResponse converts the Version a definition write left
// the Draft at to its contract body.
func newUpdateTagDefinitionResponse(t appdto.Tag) apiv0.UpdateTagDefinitionResponse {
	return apiv0.UpdateTagDefinitionResponse{Version: t.Version}
}

// newSetTagValueInput converts an apiv0.UpdateTagRequest DTO to the Runtime
// node's input; deviceID is the writer's Device, the zero UUID when a person
// writes.
func newSetTagValueInput(r apiv0.UpdateTagRequest, tagID, deviceID uuid.UUID) runtimeapp.SetTagValueInput {
	return runtimeapp.SetTagValueInput{TagID: tagID, Value: r.Value, Quality: r.Quality, DeviceID: deviceID}
}

func newDeviceResponse(d appdto.Device) apiv0.DeviceResponse {
	return apiv0.DeviceResponse{
		ID:       d.ID,
		Name:     d.Name,
		Comment:  d.Comment,
		Protocol: d.Protocol,
		Config:   apiv0.JSONObject(d.Config),
		Version:  d.Version,
	}
}

func newGetDevicesResponse(list []appdto.Device) apiv0.GetDevicesResponse {
	items := make([]apiv0.DeviceResponse, len(list))
	for i, d := range list {
		items[i] = newDeviceResponse(d)
	}
	return apiv0.GetDevicesResponse{Devices: items}
}

func newCreateDeviceResponse(d appdto.Device) apiv0.CreateDeviceResponse {
	return apiv0.CreateDeviceResponse{ID: d.ID, Version: d.Version}
}

func newUpdateDeviceResponse(d appdto.Device) apiv0.UpdateDeviceResponse {
	return apiv0.UpdateDeviceResponse{Version: d.Version}
}

func newCreateDeviceInput(r apiv0.CreateDeviceRequest) appdto.DeviceInput {
	return appdto.DeviceInput{Name: r.Name, Comment: r.Comment, Protocol: r.Protocol, Config: json.RawMessage(r.Config)}
}

func newUpdateDeviceInput(r apiv0.UpdateDeviceRequest) appdto.DeviceInput {
	return appdto.DeviceInput{Name: r.Name, Comment: r.Comment, Protocol: r.Protocol, Config: json.RawMessage(r.Config)}
}

func newEnvironmentResponse(e appdto.Environment) apiv0.EnvironmentResponse {
	return apiv0.EnvironmentResponse{ID: e.ID, Name: e.Name, Comment: e.Comment, Version: e.Version}
}

func newGetEnvironmentsResponse(list []appdto.Environment) apiv0.GetEnvironmentsResponse {
	items := make([]apiv0.EnvironmentResponse, len(list))
	for i, e := range list {
		items[i] = newEnvironmentResponse(e)
	}
	return apiv0.GetEnvironmentsResponse{Environments: items}
}

func newCreateEnvironmentResponse(e appdto.Environment) apiv0.CreateEnvironmentResponse {
	return apiv0.CreateEnvironmentResponse{ID: e.ID, Version: e.Version}
}

func newUpdateEnvironmentResponse(e appdto.Environment) apiv0.UpdateEnvironmentResponse {
	return apiv0.UpdateEnvironmentResponse{Version: e.Version}
}

func newCreateEnvironmentInput(r apiv0.CreateEnvironmentRequest) appdto.EnvironmentInput {
	return appdto.EnvironmentInput{Name: r.Name, Comment: r.Comment}
}

func newUpdateEnvironmentInput(r apiv0.UpdateEnvironmentRequest) appdto.EnvironmentInput {
	return appdto.EnvironmentInput{Name: r.Name, Comment: r.Comment}
}

func newEnvironmentDeviceResponse(p appdto.EnvironmentDevice) apiv0.EnvironmentDeviceResponse {
	return apiv0.EnvironmentDeviceResponse{
		EnvironmentID: p.EnvironmentID,
		DeviceID:      p.DeviceID,
		Params:        apiv0.JSONObject(p.Params),
		Version:       p.Version,
	}
}

func newGetEnvironmentDevicesResponse(list []appdto.EnvironmentDevice) apiv0.GetEnvironmentDevicesResponse {
	items := make([]apiv0.EnvironmentDeviceResponse, len(list))
	for i, p := range list {
		items[i] = newEnvironmentDeviceResponse(p)
	}
	return apiv0.GetEnvironmentDevicesResponse{Devices: items}
}

func newUpdateEnvironmentDeviceInput(r apiv0.UpdateEnvironmentDeviceRequest) appdto.EnvironmentDeviceInput {
	return appdto.EnvironmentDeviceInput{Params: json.RawMessage(r.Params)}
}

func newDeviceTokenResponse(issued runtimeapp.IssuedDeviceToken) apiv0.DeviceTokenResponse {
	return apiv0.DeviceTokenResponse{Token: issued.Secret}
}

func newDeviceTokenMetadataResponse(t runtimeapp.DeviceToken) apiv0.DeviceTokenMetadataResponse {
	return apiv0.DeviceTokenMetadataResponse{
		DeviceID:    t.DeviceID,
		Fingerprint: t.Fingerprint,
		IssuedAt:    t.IssuedAt.UTC(),
	}
}

func newGetDeviceTokensResponse(list []runtimeapp.DeviceToken) apiv0.GetDeviceTokensResponse {
	items := make([]apiv0.DeviceTokenMetadataResponse, len(list))
	for i, t := range list {
		items[i] = newDeviceTokenMetadataResponse(t)
	}
	return apiv0.GetDeviceTokensResponse{Tokens: items}
}

func newDeviceConfigResponse(c runtimeapp.DeviceConfig) apiv0.DeviceConfigResponse {
	tags := make([]apiv0.DeviceConfigTagResponse, len(c.Tags))
	for i, t := range c.Tags {
		tags[i] = apiv0.DeviceConfigTagResponse{ID: t.ID, Name: t.Name, Type: t.Type}
	}
	return apiv0.DeviceConfigResponse{
		Device: apiv0.DeviceConfigDeviceResponse{
			ID:       c.Device.ID,
			Name:     c.Device.Name,
			Protocol: c.Device.Protocol,
			Config:   apiv0.JSONObject(c.Device.Config),
		},
		Environment: apiv0.DeviceConfigEnvironmentResponse{ID: c.Environment.ID, Name: c.Environment.Name},
		Connection:  apiv0.DeviceConfigConnectionResponse{Params: apiv0.JSONObject(c.Connection)},
		Tags:        tags,
	}
}

func newSceneResponse(s appdto.Scene) apiv0.SceneResponse {
	return apiv0.SceneResponse{
		ID:             s.ID,
		Name:           s.Name,
		Width:          s.Width,
		Height:         s.Height,
		BackgroundHTML: s.BackgroundHTML,
		Version:        s.Version,
	}
}

func newGetScenesResponse(list []appdto.Scene) apiv0.GetScenesResponse {
	items := make([]apiv0.SceneResponse, len(list))
	for i, s := range list {
		items[i] = newSceneResponse(s)
	}
	return apiv0.GetScenesResponse{Scenes: items}
}

func newCreateSceneResponse(s appdto.Scene) apiv0.CreateSceneResponse {
	return apiv0.CreateSceneResponse{ID: s.ID, Version: s.Version}
}

func newUpdateSceneResponse(s appdto.Scene) apiv0.UpdateSceneResponse {
	return apiv0.UpdateSceneResponse{Version: s.Version}
}

func newCreateSceneInput(r apiv0.CreateSceneRequest) appdto.SceneInput {
	return appdto.SceneInput{
		Name:           r.Name,
		Width:          r.Width,
		Height:         r.Height,
		BackgroundHTML: r.BackgroundHTML,
	}
}

func newUpdateSceneInput(r apiv0.UpdateSceneRequest) appdto.SceneInput {
	return appdto.SceneInput{
		Name:           r.Name,
		Width:          r.Width,
		Height:         r.Height,
		BackgroundHTML: r.BackgroundHTML,
	}
}

func portBindingDTOsToAppDTOs(bindings []apiv0.PortBinding) []appdto.PortBinding {
	result := make([]appdto.PortBinding, len(bindings))
	for i, b := range bindings {
		result[i] = appdto.PortBinding{PortName: b.PortName, TagID: b.TagID}
	}
	return result
}

func appPortBindingsToRest(bindings []appdto.PortBinding) []apiv0.PortBinding {
	result := make([]apiv0.PortBinding, len(bindings))
	for i, b := range bindings {
		result[i] = apiv0.PortBinding{PortName: b.PortName, TagID: b.TagID}
	}
	return result
}

func newWidgetResponse(w appdto.Widget) apiv0.WidgetResponse {
	labels := w.Labels
	if labels == nil {
		labels = []string{}
	}
	portBindings := appPortBindingsToRest(w.PortBindings)
	return apiv0.WidgetResponse{
		ID:   w.ID,
		Name: w.Name,
		Position: apiv0.PositionResponse{
			X: w.X,
			Y: w.Y,
			Z: w.Z,
		},
		Size: apiv0.SizeResponse{
			Width:  w.Width,
			Height: w.Height,
		},
		Origin: apiv0.OriginResponse{
			X: w.OriginX,
			Y: w.OriginY,
		},
		Rotation: apiv0.RotationResponse{
			Degrees: w.RotationDegrees,
		},
		TransformMatrix: apiv0.TransformMatrixResponse{
			A:   w.TransformMatrix.A,
			B:   w.TransformMatrix.B,
			C:   w.TransformMatrix.C,
			D:   w.TransformMatrix.D,
			E:   w.TransformMatrix.E,
			F:   w.TransformMatrix.F,
			CSS: w.TransformMatrix.CSS,
		},
		TypeID:       w.TypeID,
		SceneID:      w.SceneID,
		Version:      w.Version,
		Labels:       labels,
		PortBindings: portBindings,
	}
}

func newGetWidgetsResponse(list []appdto.Widget) apiv0.GetWidgetsResponse {
	items := make([]apiv0.WidgetResponse, len(list))
	for i, w := range list {
		items[i] = newWidgetResponse(w)
	}
	return apiv0.GetWidgetsResponse{Widgets: items}
}

func newCreateWidgetResponse(w appdto.Widget) apiv0.CreateWidgetResponse {
	return apiv0.CreateWidgetResponse{ID: w.ID, Version: w.Version}
}

func newUpdateWidgetResponse(w appdto.Widget) apiv0.UpdateWidgetResponse {
	return apiv0.UpdateWidgetResponse{Version: w.Version}
}

func newMoveWidgetsInput(r apiv0.MoveWidgetsRequest) []appdto.WidgetMove {
	moves := make([]appdto.WidgetMove, len(r.Moves))
	for i, m := range r.Moves {
		moves[i] = appdto.WidgetMove{WidgetID: m.WidgetID, X: m.X, Y: m.Y}
	}
	return moves
}

func newMoveWidgetsResponse(version int) apiv0.MoveWidgetsResponse {
	return apiv0.MoveWidgetsResponse{Version: version}
}

func newCreateWidgetInput(r apiv0.CreateWidgetRequest) appdto.WidgetInput {
	return appdto.WidgetInput{
		Name:            r.Name,
		X:               r.Position.X,
		Y:               r.Position.Y,
		Z:               r.Position.Z,
		Width:           r.Size.Width,
		Height:          r.Size.Height,
		OriginX:         r.Origin.X,
		OriginY:         r.Origin.Y,
		RotationDegrees: r.Rotation.Degrees,
		TypeID:          r.TypeID,
		Labels:          r.Labels,
		PortBindings:    portBindingDTOsToAppDTOs(r.PortBindings),
	}
}

func newUpdateWidgetInput(r apiv0.UpdateWidgetRequest) appdto.WidgetInput {
	return appdto.WidgetInput{
		Name:            r.Name,
		X:               r.Position.X,
		Y:               r.Position.Y,
		Z:               r.Position.Z,
		Width:           r.Size.Width,
		Height:          r.Size.Height,
		OriginX:         r.Origin.X,
		OriginY:         r.Origin.Y,
		RotationDegrees: r.Rotation.Degrees,
		TypeID:          r.TypeID,
		Labels:          r.Labels,
		PortBindings:    portBindingDTOsToAppDTOs(r.PortBindings),
	}
}

func inputPortDTOsToAppDTOs(ports []apiv0.InputPort) []appdto.InputPort {
	result := make([]appdto.InputPort, len(ports))
	for i, p := range ports {
		result[i] = appdto.InputPort{
			Name:        p.Name,
			Description: p.Description,
			TypeHint:    p.TypeHint,
		}
	}
	return result
}

func appInputPortsToRest(ports []appdto.InputPort) []apiv0.InputPort {
	result := make([]apiv0.InputPort, len(ports))
	for i, p := range ports {
		result[i] = apiv0.InputPort{
			Name:        p.Name,
			Description: p.Description,
			TypeHint:    p.TypeHint,
		}
	}
	return result
}

func newWidgetTypeResponse(wt appdto.WidgetType) apiv0.WidgetTypeResponse {
	return apiv0.WidgetTypeResponse{
		ID:             wt.ID,
		LibraryID:      wt.LibraryID,
		Name:           wt.Name,
		Description:    wt.Description,
		HtmlTemplate:   wt.HtmlTemplate,
		Script:         wt.Script,
		ScriptLanguage: wt.ScriptLanguage,
		DefaultWidth:   wt.DefaultWidth,
		DefaultHeight:  wt.DefaultHeight,
		InputPorts:     appInputPortsToRest(wt.InputPorts),
		Version:        wt.Version,
	}
}

func newGetWidgetTypesResponse(list []appdto.WidgetType) apiv0.GetWidgetTypesResponse {
	items := make([]apiv0.WidgetTypeResponse, len(list))
	for i, wt := range list {
		items[i] = newWidgetTypeResponse(wt)
	}
	return apiv0.GetWidgetTypesResponse{WidgetTypes: items}
}

func newCreateWidgetTypeResponse(wt appdto.WidgetType) apiv0.CreateWidgetTypeResponse {
	return apiv0.CreateWidgetTypeResponse{ID: wt.ID, Version: wt.Version}
}

func newUpdateWidgetTypeResponse(wt appdto.WidgetType) apiv0.UpdateWidgetTypeResponse {
	return apiv0.UpdateWidgetTypeResponse{Version: wt.Version}
}

func newCreateWidgetTypeInput(r apiv0.CreateWidgetTypeRequest) appdto.WidgetTypeInput {
	description := r.Description
	return appdto.WidgetTypeInput{
		Name:           r.Name,
		Description:    &description,
		HtmlTemplate:   r.HtmlTemplate,
		Script:         r.Script,
		ScriptLanguage: r.ScriptLanguage,
		DefaultWidth:   r.DefaultWidth,
		DefaultHeight:  r.DefaultHeight,
		InputPorts:     inputPortDTOsToAppDTOs(r.InputPorts),
	}
}

func newUpdateWidgetTypeInput(r apiv0.UpdateWidgetTypeRequest) appdto.WidgetTypeInput {
	return appdto.WidgetTypeInput{
		Name:           r.Name,
		Description:    r.Description,
		HtmlTemplate:   r.HtmlTemplate,
		Script:         r.Script,
		ScriptLanguage: r.ScriptLanguage,
		DefaultWidth:   r.DefaultWidth,
		DefaultHeight:  r.DefaultHeight,
		InputPorts:     inputPortDTOsToAppDTOs(r.InputPorts),
	}
}

func newWidgetTypeCopyResponse(wt appdto.WidgetTypeCopy) apiv0.WidgetTypeCopyResponse {
	return apiv0.WidgetTypeCopyResponse{
		ID:             wt.ID,
		LibraryID:      wt.LibraryID,
		Name:           wt.Name,
		Description:    wt.Description,
		HtmlTemplate:   wt.HtmlTemplate,
		Script:         wt.Script,
		ScriptLanguage: wt.ScriptLanguage,
		DefaultWidth:   wt.DefaultWidth,
		DefaultHeight:  wt.DefaultHeight,
		InputPorts:     appInputPortsToRest(wt.InputPorts),
	}
}

func newWidgetTypeCopyResponses(list []appdto.WidgetTypeCopy) []apiv0.WidgetTypeCopyResponse {
	items := make([]apiv0.WidgetTypeCopyResponse, len(list))
	for i, wt := range list {
		items[i] = newWidgetTypeCopyResponse(wt)
	}
	return items
}

func newLibraryResponse(l appdto.Library) apiv0.LibraryResponse {
	return apiv0.LibraryResponse{
		ID:                l.ID,
		Name:              l.Name,
		Description:       l.Description,
		Version:           l.Version,
		LatestSavedState:  l.LatestSavedState,
		HasUnsavedChanges: l.HasUnsavedChanges,
	}
}

func newGetLibrariesResponse(list []appdto.LibraryList) apiv0.GetLibrariesResponse {
	items := make([]apiv0.LibraryListResponse, len(list))
	for i, l := range list {
		items[i] = apiv0.LibraryListResponse{ID: l.ID, Name: l.Name, Description: l.Description, Version: l.Version, HasUnsavedChanges: l.HasUnsavedChanges}
	}
	return apiv0.GetLibrariesResponse{Libraries: items}
}

func newGetLibrariesDetailResponse(list []appdto.Library) apiv0.GetLibrariesResponse {
	items := make([]apiv0.LibraryListResponse, len(list))
	for i, l := range list {
		items[i] = apiv0.LibraryListResponse{ID: l.ID, Name: l.Name, Description: l.Description, Version: l.Version, HasUnsavedChanges: l.HasUnsavedChanges}
	}
	return apiv0.GetLibrariesResponse{Libraries: items}
}

func newSavedStateResponse(c appdto.SavedState) apiv0.SavedStateResponse {
	resp := apiv0.SavedStateResponse{
		ID:           c.ID,
		Number:       c.Number,
		Title:        c.Title,
		Author:       c.Author,
		CreatedAt:    c.CreatedAt.UTC(),
		DraftVersion: c.DraftVersion,
		ContentCounts: apiv0.SavedStateContentCounts{
			Scenes:       c.Counts.Scenes,
			Widgets:      c.Counts.Widgets,
			Tags:         c.Counts.Tags,
			Devices:      c.Counts.Devices,
			Environments: c.Counts.Environments,
			WidgetTypes:  c.Counts.WidgetTypes,
		},
	}
	if c.WidgetTypes != nil {
		resp.WidgetTypes = newWidgetTypeCopyResponses(c.WidgetTypes)
	}
	if c.Labels != nil {
		resp.Labels = newLabelResponses(c.Labels)
	}
	return resp
}

// newSavedStateLabelsResponse maps the labels a saved state carries (task 85_3).
func newSavedStateLabelsResponse(labels []appdto.Label) apiv0.SavedStateLabelsResponse {
	if labels == nil {
		labels = []appdto.Label{}
	}
	return apiv0.SavedStateLabelsResponse{Labels: newLabelResponses(labels)}
}

func newGetSavedStatesResponse(list []appdto.SavedState) apiv0.GetSavedStatesResponse {
	items := make([]apiv0.SavedStateResponse, len(list))
	for i, c := range list {
		items[i] = newSavedStateResponse(c)
	}
	return apiv0.GetSavedStatesResponse{SavedStates: items}
}

func newLibraryImportResponse(i appdto.LibraryImport) apiv0.LibraryImportResponse {
	return apiv0.LibraryImportResponse{
		LibraryID:        i.LibraryID,
		SavedStateNumber: i.SavedStateNumber,
		Title:            i.Title,
		Author:           i.Author,
		SavedAt:          i.SavedAt,
		Labels:           newLabelResponses(i.Labels),
		Version:          i.Version,
	}
}

func newGetLibraryImportsResponse(list []appdto.LibraryImport) apiv0.GetLibraryImportsResponse {
	items := make([]apiv0.LibraryImportResponse, len(list))
	for i, imported := range list {
		items[i] = newLibraryImportResponse(imported)
	}
	return apiv0.GetLibraryImportsResponse{LibraryImports: items}
}

func newAffectedWidgetResponse(w appdto.AffectedWidget) apiv0.AffectedWidgetResponse {
	return apiv0.AffectedWidgetResponse{SceneID: w.SceneID, WidgetID: w.WidgetID, Name: w.Name, TypeID: w.TypeID}
}

func newImportImpactResponse(i appdto.ImportImpact) apiv0.ImportImpactResponse {
	resp := apiv0.ImportImpactResponse{
		OrphanedWidgets: make([]apiv0.AffectedWidgetResponse, len(i.Orphaned)),
		BrokenBindings:  make([]apiv0.BrokenBindingResponse, len(i.Broken)),
	}
	for n, w := range i.Orphaned {
		resp.OrphanedWidgets[n] = newAffectedWidgetResponse(w)
	}
	for n, b := range i.Broken {
		resp.BrokenBindings[n] = apiv0.BrokenBindingResponse{
			AffectedWidgetResponse: newAffectedWidgetResponse(b.AffectedWidget),
			PortName:               b.PortName,
			TagID:                  b.TagID,
		}
	}
	return resp
}

// deployedAt formats a time as the contract states it: RFC 3339 in UTC.
func deployedAt(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// writtenAt is when a Tag state was last written, in the RFC 3339 form the
// API carries; nil (absent) for a state no supplier has written yet.
func writtenAt(t *time.Time) *string {
	if t == nil {
		return nil
	}
	formatted := deployedAt(*t)
	return &formatted
}

// newFileIssues converts the problems of a project file to the contract's
// list; an empty list stays absent from the Problem.
func newFileIssues(issues []application.FileIssue) []apiv0.FileIssue {
	if len(issues) == 0 {
		return nil
	}
	converted := make([]apiv0.FileIssue, len(issues))
	for i, issue := range issues {
		converted[i] = apiv0.FileIssue{Path: issue.Path, Message: issue.Message}
	}
	return converted
}

func newDeploymentResponse(deployment runtimeapp.Deployment) apiv0.DeploymentResponse {
	return apiv0.DeploymentResponse{
		Number:           deployment.Number,
		DeployedAt:       deployedAt(deployment.DeployedAt),
		Cause:            apiv0.DeploymentCause(deployment.Cause),
		RolledBackFrom:   deployment.RolledBackFrom,
		SavedStateNumber: deployment.SavedStateNumber,
		Content:          deployment.Content,
	}
}

func newDeployResponse(deployment appdto.Deployment) apiv0.DeployResponse {
	return apiv0.DeployResponse{Number: deployment.Number, DeployedAt: deployedAt(deployment.DeployedAt)}
}

func newRollbackResponse(deployment runtimeapp.Deployment) apiv0.DeploymentSummaryResponse {
	return newDeploymentSummary(deployment.Summary())
}

func newDeploymentSummary(summary runtimeapp.DeploymentSummary) apiv0.DeploymentSummaryResponse {
	return apiv0.DeploymentSummaryResponse{
		Number:           summary.Number,
		DeployedAt:       deployedAt(summary.DeployedAt),
		Cause:            apiv0.DeploymentCause(summary.Cause),
		RolledBackFrom:   summary.RolledBackFrom,
		SavedStateNumber: summary.SavedStateNumber,
	}
}

func newListDeploymentsResponse(summaries []runtimeapp.DeploymentSummary) apiv0.ListDeploymentsResponse {
	resp := apiv0.ListDeploymentsResponse{Deployments: make([]apiv0.DeploymentSummaryResponse, len(summaries))}
	for i, summary := range summaries {
		resp.Deployments[i] = newDeploymentSummary(summary)
	}
	return resp
}

// newLoadSavedStateResponse is the answer of a load of a saved state into the
// Draft: the Draft's new state and the saved states of Libraries it could not
// restore (task 71, task 84).
func newLoadSavedStateResponse(loaded appdto.LoadedDraft) apiv0.LoadSavedStateResponse {
	resp := apiv0.LoadSavedStateResponse{
		Version:           loaded.Version,
		HasUnsavedChanges: loaded.HasUnsavedChanges,
	}
	for _, warning := range loaded.Warnings {
		resp.Warnings = append(resp.Warnings, apiv0.DiscardWarningResponse{
			LibraryID: warning.LibraryID, SavedState: warning.SavedState, DroppedWidgets: warning.DroppedWidgets,
		})
	}
	return resp
}

// newDiscardProjectResponse is the answer of a Discard: the Draft's new state
// and the Library Imports it could not restore (task 71).
func newDiscardProjectResponse(discarded appdto.DiscardedDraft) apiv0.DiscardProjectResponse {
	resp := apiv0.DiscardProjectResponse{Version: discarded.Version}
	for _, warning := range discarded.Warnings {
		resp.Warnings = append(resp.Warnings, apiv0.DiscardWarningResponse{
			LibraryID: warning.LibraryID, SavedState: warning.SavedState, DroppedWidgets: warning.DroppedWidgets,
		})
	}
	return resp
}

func newTagStateSnapshotResponse(state runtimeapp.TagState) apiv0.TagStateResponse {
	return apiv0.TagStateResponse{
		Value: state.Value, Quality: state.Quality, Seq: state.Seq, WrittenAt: writtenAt(state.WrittenAt),
	}
}

func newGetTagStatesResponse(states []runtimeapp.TagState) apiv0.GetTagStatesResponse {
	resp := apiv0.GetTagStatesResponse{TagStates: make(map[string]apiv0.TagStateResponse, len(states))}
	for _, state := range states {
		resp.TagStates[state.ID.String()] = newTagStateSnapshotResponse(state)
	}
	return resp
}

// newOperationStateResponse maps the Runtime node's Operation state to its
// contract body: the position, the Deployment (null until the first Deploy) and
// every Tag's state by ID. tag_states is an empty object, never null.
func newOperationStateResponse(state runtimeapp.OperationState) apiv0.OperationStateResponse {
	resp := apiv0.OperationStateResponse{
		Position:  state.Position,
		TagStates: make(map[string]apiv0.TagStateResponse, len(state.TagStates)),
	}
	if state.Deployed {
		deployment := newDeploymentResponse(state.Deployment)
		resp.Deployment = &deployment
	}
	for _, tagState := range state.TagStates {
		resp.TagStates[tagState.ID.String()] = newTagStateSnapshotResponse(tagState)
	}
	return resp
}

// newDraftChangesResponse is the state of a Draft's DraftChange stack; a
// description goes only with its command (ADR 0017).
func newDraftChangesResponse(state appdto.DraftChanges) apiv0.DraftChangesResponse {
	return apiv0.DraftChangesResponse{
		Version:         state.Version,
		CanUndo:         state.CanUndo,
		CanRedo:         state.CanRedo,
		UndoDescription: state.UndoDescription,
		RedoDescription: state.RedoDescription,
	}
}

// newLibraryOrderResponse maps a person's library order to its contract body:
// the Version every write states and the IDs they placed, first to last. The
// list is empty, never null, for an order that names no library (task 81).
func newLibraryOrderResponse(order appdto.Order) apiv0.LibraryOrderResponse {
	return apiv0.LibraryOrderResponse{Version: order.Version, LibraryIDs: order.IDs}
}

// newProjectOrderResponse maps a person's project order to its contract body,
// as the library order's does (task 83).
func newProjectOrderResponse(order appdto.Order) apiv0.ProjectOrderResponse {
	return apiv0.ProjectOrderResponse{Version: order.Version, ProjectIDs: order.IDs}
}

// newWidgetTypeOrderResponse maps a person's order of one library's
// WidgetTypes to its contract body, as the library order's does: the Version
// every write states and the IDs they placed, first to last, empty never null
// (task 99).
func newWidgetTypeOrderResponse(order appdto.Order) apiv0.WidgetTypeOrderResponse {
	return apiv0.WidgetTypeOrderResponse{Version: order.Version, WidgetTypeIDs: order.IDs}
}

// newTagOrderResponse maps a person's order of one project's Tags to its
// contract body, as the scene order's does (task 102).
func newTagOrderResponse(order appdto.Order) apiv0.TagOrderResponse {
	return apiv0.TagOrderResponse{Version: order.Version, TagIDs: order.IDs}
}

// newSceneOrderResponse maps a person's order of one project's Scenes to its
// contract body, as the library order's does: the Version every write states
// and the IDs they placed, first to last, empty never null (task 101).
func newSceneOrderResponse(order appdto.Order) apiv0.SceneOrderResponse {
	return apiv0.SceneOrderResponse{Version: order.Version, SceneIDs: order.IDs}
}

// newLabelResponse maps a Label to its contract body (task 85_2; ADR 0025).
func newLabelResponse(l appdto.Label) apiv0.LabelResponse {
	return apiv0.LabelResponse{
		ID:            l.ID,
		Name:          l.Name,
		Color:         l.Color,
		AssignedCount: l.AssignedCount,
		CreatedAt:     l.CreatedAt,
	}
}

// newGetLabelsResponse maps the labels, ordered by name ignoring case.
func newGetLabelsResponse(labels []appdto.Label) apiv0.GetLabelsResponse {
	return apiv0.GetLabelsResponse{Labels: newLabelResponses(labels)}
}

// newLabelResponses maps the labels in their order.
func newLabelResponses(labels []appdto.Label) []apiv0.LabelResponse {
	items := make([]apiv0.LabelResponse, len(labels))
	for i, l := range labels {
		items[i] = newLabelResponse(l)
	}
	return items
}
