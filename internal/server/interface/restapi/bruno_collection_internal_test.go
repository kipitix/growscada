package restapi

import (
	"testing"

	apiv0 "github.com/kipitix/growscada/contract/api/v0"
	projectv0 "github.com/kipitix/growscada/contract/project/v0"
	"github.com/kipitix/growscada/internal/brunotest"
	"github.com/kipitix/growscada/internal/server/interface/eventbus"
)

// projectPrefix and libraryPrefix are the pattern prefixes of the routes of
// a project's content and of a library's.
var (
	projectPrefix = apiv0.PathPrefix + apiv0.ProjectPath(projectResource.wildcard())
	libraryPrefix = apiv0.PathPrefix + apiv0.LibraryPath(libraryResource.wildcard())
)

// requestBodies maps the pattern of every route that takes a body to the type
// its handler decodes; a POST/PUT/PATCH route without a body maps to nil.
var requestBodies = map[string]any{
	"POST " + apiv0.PathPrefix + "/projects":                                                                             apiv0.CreateProjectRequest{},
	"PUT " + projectPrefix:                                                                                               apiv0.UpdateProjectRequest{},
	"POST " + projectPrefix + "/tags":                                                                                    apiv0.CreateTagRequest{},
	"PUT " + projectPrefix + "/tags/" + tagResource.wildcard():                                                           apiv0.UpdateTagDefinitionRequest{},
	"PATCH " + projectPrefix + "/tags/" + tagResource.wildcard() + "/value":                                              apiv0.UpdateTagRequest{},
	"POST " + apiv0.PathPrefix + "/libraries":                                                                            apiv0.CreateLibraryRequest{},
	"PUT " + apiv0.PathPrefix + apiv0.LibraryOrderPath:                                                                   apiv0.SetLibraryOrderRequest{},
	"PUT " + apiv0.PathPrefix + apiv0.ProjectOrderPath:                                                                   apiv0.SetProjectOrderRequest{},
	"PUT " + apiv0.PathPrefix + apiv0.WidgetTypeOrderPath(libraryResource.wildcard()):                                    apiv0.SetWidgetTypeOrderRequest{},
	"PUT " + apiv0.PathPrefix + apiv0.SceneOrderPath(projectResource.wildcard()):                                         apiv0.SetSceneOrderRequest{},
	"PUT " + apiv0.PathPrefix + apiv0.TagOrderPath(projectResource.wildcard()):                                           apiv0.SetTagOrderRequest{},
	"POST " + apiv0.PathPrefix + apiv0.LabelPath:                                                                         apiv0.CreateLabelRequest{},
	"PATCH " + apiv0.PathPrefix + apiv0.LabelPath + "/" + labelResource.wildcard():                                       apiv0.UpdateLabelRequest{},
	"PUT " + libraryPrefix:                                                                                               apiv0.UpdateLibraryRequest{},
	"POST " + libraryPrefix + "/discard":                                                                                 nil,
	"POST " + libraryPrefix + apiv0.DraftChangesUndoPath:                                                                 apiv0.DraftChangeCommandRequest{},
	"POST " + libraryPrefix + apiv0.DraftChangesRedoPath:                                                                 apiv0.DraftChangeCommandRequest{},
	"POST " + libraryPrefix + "/widget-types":                                                                            apiv0.CreateWidgetTypeRequest{},
	"PUT " + libraryPrefix + "/widget-types/" + widgetTypeResource.wildcard():                                            apiv0.UpdateWidgetTypeRequest{},
	"PUT " + projectPrefix + "/library-imports/" + libraryImportResource.wildcard():                                      apiv0.PutLibraryImportRequest{},
	"POST " + projectPrefix + "/scenes/" + sceneResource.wildcard() + "/widgets":                                         apiv0.CreateWidgetRequest{},
	"PATCH " + projectPrefix + "/scenes/" + sceneResource.wildcard() + "/widgets":                                        apiv0.MoveWidgetsRequest{},
	"PUT " + projectPrefix + "/scenes/" + sceneResource.wildcard() + "/widgets/" + widgetResource.wildcard():             apiv0.UpdateWidgetRequest{},
	"POST " + projectPrefix + "/scenes":                                                                                  apiv0.CreateSceneRequest{},
	"PUT " + projectPrefix + "/scenes/" + sceneResource.wildcard():                                                       apiv0.UpdateSceneRequest{},
	"POST " + projectPrefix + "/devices":                                                                                 apiv0.CreateDeviceRequest{},
	"PUT " + projectPrefix + "/devices/" + deviceResource.wildcard():                                                     apiv0.UpdateDeviceRequest{},
	"POST " + projectPrefix + "/devices/" + deviceResource.wildcard() + "/token":                                         nil,
	"POST " + projectPrefix + "/devices/" + deviceResource.wildcard() + "/token/rotate":                                  nil,
	"POST " + projectPrefix + "/environments":                                                                            apiv0.CreateEnvironmentRequest{},
	"PUT " + projectPrefix + "/environments/" + environmentResource.wildcard():                                           apiv0.UpdateEnvironmentRequest{},
	"PUT " + projectPrefix + "/environments/" + environmentResource.wildcard() + "/devices/" + deviceResource.wildcard(): apiv0.UpdateEnvironmentDeviceRequest{},
	"POST " + projectPrefix + "/deploy":                                                                                  nil,
	"POST " + projectPrefix + "/deployments/" + deploymentResource.wildcard() + "/rollback":                              nil,
	"POST " + projectPrefix + removedDeploymentsPath + "/" + deploymentResource.wildcard() + "/rollback":                 nil,
	"POST " + projectPrefix + "/discard":                                                                                 nil,
	"POST " + projectPrefix + "/revert-to-deployed":                                                                      nil,
	"POST " + projectPrefix + "/projectfile":                                                                             projectv0.ProjectFile{},
	"POST " + projectPrefix + "/projectfile/deploy":                                                                      projectv0.ProjectFile{},
	"POST " + projectPrefix + apiv0.ActivityPath:                                                                         apiv0.ReportActivityRequest{},
	"POST " + projectPrefix + apiv0.DraftChangesUndoPath:                                                                 apiv0.DraftChangeCommandRequest{},
	"POST " + projectPrefix + apiv0.DraftChangesRedoPath:                                                                 apiv0.DraftChangeCommandRequest{},
	"POST " + projectPrefix + apiv0.SavedStatePath:                                                                       apiv0.CreateSavedStateRequest{},
	"PATCH " + projectPrefix + apiv0.SavedStatePath + "/" + savedStateResource.wildcard():                                apiv0.RenameSavedStateRequest{},
	"POST " + projectPrefix + apiv0.SavedStatePath + "/" + savedStateResource.wildcard() + apiv0.SavedStateLoadPath:      nil,
	"POST " + projectPrefix + apiv0.SavedStatePath + "/" + savedStateResource.wildcard() + apiv0.SavedStateDeployPath:    nil,
	"POST " + libraryPrefix + apiv0.SavedStatePath:                                                                       apiv0.CreateSavedStateRequest{},
	"PATCH " + libraryPrefix + apiv0.SavedStatePath + "/" + savedStateResource.wildcard():                                apiv0.RenameSavedStateRequest{},
	"POST " + libraryPrefix + apiv0.SavedStatePath + "/" + savedStateResource.wildcard() + apiv0.SavedStateLoadPath:      nil,
	"PUT " + libraryPrefix + apiv0.SavedStatePath + "/" + savedStateResource.wildcard() + apiv0.SavedStateLabelsPath + "/" + labelResource.wildcard(): nil,
	"PUT " + projectPrefix + apiv0.SavedStatePath + "/" + savedStateResource.wildcard() + apiv0.SavedStateLabelsPath + "/" + labelResource.wildcard(): nil,
	// The removed editing-lock routes (ADR 0022) answer 410 without a body.
	"POST " + projectPrefix + removedDraftLockPath:               nil,
	"POST " + projectPrefix + removedDraftLockPath + "/takeover": nil,
	"POST " + libraryPrefix + removedDraftLockPath:               nil,
	"POST " + libraryPrefix + removedDraftLockPath + "/takeover": nil,
	// The removed Commit routes answer 410 without a body (task 88_2).
	"POST " + projectPrefix + removedSavedStatesPath:                                                                                                    nil,
	"PATCH " + projectPrefix + removedSavedStatesPath + "/" + savedStateResource.wildcard():                                                             nil,
	"POST " + projectPrefix + removedSavedStatesPath + "/" + savedStateResource.wildcard() + apiv0.SavedStateLoadPath:                                   nil,
	"POST " + projectPrefix + removedSavedStatesPath + "/" + savedStateResource.wildcard() + apiv0.SavedStateDeployPath:                                 nil,
	"PUT " + projectPrefix + removedSavedStatesPath + "/" + savedStateResource.wildcard() + apiv0.SavedStateLabelsPath + "/" + labelResource.wildcard(): nil,
	"POST " + libraryPrefix + removedSavedStatesPath:                                                                                                    nil,
	"PATCH " + libraryPrefix + removedSavedStatesPath + "/" + savedStateResource.wildcard():                                                             nil,
	"POST " + libraryPrefix + removedSavedStatesPath + "/" + savedStateResource.wildcard() + apiv0.SavedStateLoadPath:                                   nil,
	"PUT " + libraryPrefix + removedSavedStatesPath + "/" + savedStateResource.wildcard() + apiv0.SavedStateLabelsPath + "/" + labelResource.wildcard(): nil,
}

// TestBrunoCollection checks that the growscada_server Bruno collection
// keeps up with the API: every request hits a route, every route has a
// request and every body decodes as its handler decodes it.
func TestBrunoCollection(t *testing.T) {
	router := NewRouter(Services{}, eventbus.NewEventBus(), 1)
	t.Cleanup(router.Close)
	var patterns []string
	for _, rt := range router.routes() {
		patterns = append(patterns, rt.pattern)
	}
	brunotest.Check(t, brunotest.Collection{
		Dir:      brunotest.CollectionDir("growscada_server"),
		Patterns: patterns,
		Bodies:   requestBodies,
		Decode:   decodeStrict,
	})
}
