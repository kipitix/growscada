package repositories

import (
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/kipitix/growscada/internal/server/domain/settings"
)

// libraryOrderPayload is the stored shape of the library_order setting: a
// document, so the key can gain fields later without a migration.
type libraryOrderPayload struct {
	LibraryIDs []uuid.UUID `json:"library_ids"`
}

// encodeLibraryOrder encodes the order as the row's payload.
func encodeLibraryOrder(order settings.Order) ([]byte, error) {
	payload, err := json.Marshal(libraryOrderPayload{LibraryIDs: order.IDs()})
	if err != nil {
		return nil, fmt.Errorf("cannot encode library order: %w", err)
	}
	return payload, nil
}

// decodeLibraryOrder decodes the order of a row's payload. Duplicates and the
// zero ID are normalized away, as a client's request is.
func decodeLibraryOrder(payload []byte) (settings.Order, error) {
	var stored libraryOrderPayload
	if err := json.Unmarshal(payload, &stored); err != nil {
		return settings.Order{}, fmt.Errorf("cannot decode library order: %w", err)
	}
	return settings.NewOrder(stored.LibraryIDs), nil
}

// projectOrderPayload is the stored shape of the project_order setting
// (task 83): a document of its own, so each key keeps its own field name.
type projectOrderPayload struct {
	ProjectIDs []uuid.UUID `json:"project_ids"`
}

// encodeProjectOrder encodes the order as the row's payload.
func encodeProjectOrder(order settings.Order) ([]byte, error) {
	payload, err := json.Marshal(projectOrderPayload{ProjectIDs: order.IDs()})
	if err != nil {
		return nil, fmt.Errorf("cannot encode project order: %w", err)
	}
	return payload, nil
}

// decodeProjectOrder decodes the order of a row's payload. Duplicates and the
// zero ID are normalized away, as a client's request is.
func decodeProjectOrder(payload []byte) (settings.Order, error) {
	var stored projectOrderPayload
	if err := json.Unmarshal(payload, &stored); err != nil {
		return settings.Order{}, fmt.Errorf("cannot decode project order: %w", err)
	}
	return settings.NewOrder(stored.ProjectIDs), nil
}

// widgetTypeOrderPayload is the stored shape of the widget_type_order setting
// of one library (task 99): a document of its own, so each key keeps its own
// field name.
type widgetTypeOrderPayload struct {
	WidgetTypeIDs []uuid.UUID `json:"widget_type_ids"`
}

// encodeWidgetTypeOrder encodes the order as the row's payload.
func encodeWidgetTypeOrder(order settings.Order) ([]byte, error) {
	payload, err := json.Marshal(widgetTypeOrderPayload{WidgetTypeIDs: order.IDs()})
	if err != nil {
		return nil, fmt.Errorf("cannot encode widget type order: %w", err)
	}
	return payload, nil
}

// decodeWidgetTypeOrder decodes the order of a row's payload. Duplicates and
// the zero ID are normalized away, as a client's request is.
func decodeWidgetTypeOrder(payload []byte) (settings.Order, error) {
	var stored widgetTypeOrderPayload
	if err := json.Unmarshal(payload, &stored); err != nil {
		return settings.Order{}, fmt.Errorf("cannot decode widget type order: %w", err)
	}
	return settings.NewOrder(stored.WidgetTypeIDs), nil
}

// sceneOrderPayload is the stored shape of the scene_order setting of one
// project (task 101): a document of its own, so each key keeps its own field
// name.
type sceneOrderPayload struct {
	SceneIDs []uuid.UUID `json:"scene_ids"`
}

// encodeSceneOrder encodes the order as the row's payload.
func encodeSceneOrder(order settings.Order) ([]byte, error) {
	payload, err := json.Marshal(sceneOrderPayload{SceneIDs: order.IDs()})
	if err != nil {
		return nil, fmt.Errorf("cannot encode scene order: %w", err)
	}
	return payload, nil
}

// decodeSceneOrder decodes the order of a row's payload. Duplicates and the
// zero ID are normalized away, as a client's request is.
func decodeSceneOrder(payload []byte) (settings.Order, error) {
	var stored sceneOrderPayload
	if err := json.Unmarshal(payload, &stored); err != nil {
		return settings.Order{}, fmt.Errorf("cannot decode scene order: %w", err)
	}
	return settings.NewOrder(stored.SceneIDs), nil
}

// tagOrderPayload is the stored shape of the tag_order setting of one project
// (task 102): a document of its own, so each key keeps its own field name.
type tagOrderPayload struct {
	TagIDs []uuid.UUID `json:"tag_ids"`
}

// encodeTagOrder encodes the order as the row's payload.
func encodeTagOrder(order settings.Order) ([]byte, error) {
	payload, err := json.Marshal(tagOrderPayload{TagIDs: order.IDs()})
	if err != nil {
		return nil, fmt.Errorf("cannot encode tag order: %w", err)
	}
	return payload, nil
}

// decodeTagOrder decodes the order of a row's payload. Duplicates and the zero
// ID are normalized away, as a client's request is.
func decodeTagOrder(payload []byte) (settings.Order, error) {
	var stored tagOrderPayload
	if err := json.Unmarshal(payload, &stored); err != nil {
		return settings.Order{}, fmt.Errorf("cannot decode tag order: %w", err)
	}
	return settings.NewOrder(stored.TagIDs), nil
}
