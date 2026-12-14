package apiv0

import (
	"testing"

	"github.com/kipitix/growscada/contract/internal/jsonschema"
)

func TestSchemaIsCommitted(t *testing.T) {
	jsonschema.CheckCommitted(t, "../../../schemas/api/"+SchemaVersion().String()+".json", jsonschema.Document{
		ID:    "https://github.com/kipitix/growscada/schemas/api/" + SchemaVersion().String() + ".json",
		Title: "GrowSCADA server API " + SchemaVersion().String(),
		Tag:   "json",
		Roots: []any{
			TagResponse{}, GetTagsResponse{}, CreateTagRequest{}, CreateTagResponse{}, UpdateTagRequest{}, UpdateTagResponse{},
			SceneResponse{}, GetScenesResponse{}, CreateSceneRequest{}, CreateSceneResponse{}, UpdateSceneRequest{}, UpdateSceneResponse{},
			WidgetResponse{}, GetWidgetsResponse{}, CreateWidgetRequest{}, CreateWidgetResponse{}, UpdateWidgetRequest{}, UpdateWidgetResponse{},
			MoveWidgetsRequest{}, WidgetMoveRequest{}, MoveWidgetsResponse{},
			WidgetTypeResponse{}, GetWidgetTypesResponse{}, GetImportedWidgetTypesResponse{},
			CreateWidgetTypeRequest{}, CreateWidgetTypeResponse{}, UpdateWidgetTypeRequest{}, UpdateWidgetTypeResponse{},
			LibraryResponse{}, GetLibrariesResponse{}, CreateLibraryRequest{}, CreateLibraryResponse{}, UpdateLibraryRequest{}, UpdateLibraryResponse{},
			DraftStateResponse{}, DiscardLibraryResponse{}, LoadSavedStateResponse{},
			LibraryOrderResponse{}, SetLibraryOrderRequest{}, ProjectOrderResponse{}, SetProjectOrderRequest{},
			WidgetTypeOrderResponse{}, SetWidgetTypeOrderRequest{},
			LabelResponse{}, GetLabelsResponse{}, CreateLabelRequest{}, UpdateLabelRequest{},
			LibraryImportResponse{}, GetLibraryImportsResponse{}, PutLibraryImportRequest{}, ImportImpactResponse{},
			AffectedWidgetResponse{}, BrokenBindingResponse{},
			ProjectResponse{}, GetProjectsResponse{}, CreateProjectRequest{}, CreateProjectResponse{}, UpdateProjectRequest{}, UpdateProjectResponse{},
			DeviceResponse{}, GetDevicesResponse{}, CreateDeviceRequest{}, CreateDeviceResponse{}, UpdateDeviceRequest{}, UpdateDeviceResponse{},
			EnvironmentResponse{}, GetEnvironmentsResponse{}, CreateEnvironmentRequest{}, CreateEnvironmentResponse{}, UpdateEnvironmentRequest{}, UpdateEnvironmentResponse{},
			EnvironmentDeviceResponse{}, GetEnvironmentDevicesResponse{}, UpdateEnvironmentDeviceRequest{},
			DeviceTokenResponse{}, DeviceTokenMetadataResponse{}, GetDeviceTokensResponse{},
			DeviceConfigResponse{}, DeviceConfigDeviceResponse{}, DeviceConfigEnvironmentResponse{}, DeviceConfigConnectionResponse{}, DeviceConfigTagResponse{},
			DeviceIdentityResponse{},
			DeploymentResponse{}, DeploymentSummaryResponse{}, ListDeploymentsResponse{},
			DeployResponse{}, DiscardProjectResponse{}, TagStateResponse{}, GetTagStatesResponse{},
			JournalResponse{}, OperationStateResponse{},
			ReportActivityRequest{}, ActivityPageResponse{},
			PresenceSessionEvent{}, PresenceSnapshotEvent{}, PresenceSession{}, PresenceTarget{},
			PresenceActivityEvent{}, PresenceSessionEndEvent{}, PresenceResetEvent{},
			DraftChangesResponse{}, DraftChangeCommandRequest{},
			SavedStateResponse{}, GetSavedStatesResponse{}, CreateSavedStateRequest{}, RenameSavedStateRequest{},
			SavedStateLabelsResponse{},
			Event{}, Problem{},
		},
	})
}
