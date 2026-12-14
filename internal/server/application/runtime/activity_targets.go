package runtime

import (
	"github.com/google/uuid"

	projectv0 "github.com/kipitix/growscada/contract/project/v0"
)

// projectFileContent is the slice of a Deployment's ProjectFile the Activity
// target check reads: every Scene's ID and its Widgets' IDs.
type projectFileContent struct {
	scenes []sceneContent
}

type sceneContent struct {
	id        uuid.UUID
	widgetIDs []uuid.UUID
}

// deploymentContent turns the document of a Deployment into the slices target
// validation reads. It reads no Engineering aggregate: the document is the
// Runtime node's copy (ADR 0011).
func deploymentContent(file projectv0.ProjectFile) projectFileContent {
	content := projectFileContent{scenes: make([]sceneContent, len(file.Scenes))}
	for i, scene := range file.Scenes {
		widgetIDs := make([]uuid.UUID, len(scene.Widgets))
		for j, widget := range scene.Widgets {
			widgetIDs[j] = widget.ID
		}
		content.scenes[i] = sceneContent{id: scene.ID, widgetIDs: widgetIDs}
	}
	return content
}
