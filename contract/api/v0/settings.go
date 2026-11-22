package apiv0

import "github.com/google/uuid"

// LibraryOrderPath is the path, under PathPrefix, of the library order of the
// person the server acts for (task 81): a per-user setting, stored apart from
// the libraries it orders (ADR 0024).
const LibraryOrderPath = "/settings/library-order"

// LibraryOrderResponse is the HTTP DTO of a person's library order: the
// Version every write of it states, and the IDs of the libraries the person
// placed, first to last. It holds only the libraries they moved: the rest
// follow them, by name, and the client merges the two — a library the order
// does not name is not an error. Version 0 with an empty list is a person who
// never reordered, and Version 0 is also what their first write states.
type LibraryOrderResponse struct {
	Version    int         `json:"version"`
	LibraryIDs []uuid.UUID `json:"library_ids"`
}

// SetLibraryOrderRequest is the HTTP DTO of PUT /settings/library-order: the
// whole order the client shows and the Version it read (0 when there was
// none). LibraryIDs is required and always an array: an absent list is 400,
// and [] places no library. Repetitions are dropped and the IDs of libraries
// that do not exist are tolerated: an order is a view of the libraries, never
// an invariant about them (ADR 0024). A stale Version is 409, so a newer order
// is not overwritten silently.
type SetLibraryOrderRequest struct {
	Version    int         `json:"version"`
	LibraryIDs []uuid.UUID `json:"library_ids"`
}

// ProjectOrderPath is the path, under PathPrefix, of the project order of the
// person the server acts for (task 83): the same per-user setting as the
// library order, stored under its own key (ADR 0024).
const ProjectOrderPath = "/settings/project-order"

// ProjectOrderResponse is the HTTP DTO of a person's project order: the
// Version every write of it states, and the IDs of the projects the person
// placed, first to last. It holds only the projects they moved: the rest
// follow them, by name, and the client merges the two. Version 0 with an empty
// list is a person who never reordered.
type ProjectOrderResponse struct {
	Version    int         `json:"version"`
	ProjectIDs []uuid.UUID `json:"project_ids"`
}

// SetProjectOrderRequest is the HTTP DTO of PUT /settings/project-order: the
// whole order the client shows and the Version it read (0 when there was
// none). ProjectIDs is required and always an array: an absent list is 400,
// and [] places no project. Repetitions are dropped and the IDs of projects
// that do not exist are tolerated, as the library order's are (ADR 0024).
type SetProjectOrderRequest struct {
	Version    int         `json:"version"`
	ProjectIDs []uuid.UUID `json:"project_ids"`
}

// WidgetTypeOrderPath is the path, under PathPrefix, of the order of the
// WidgetTypes of the library with the given ID (task 99): a per-user setting
// per library, stored apart from the Draft whose types it orders (ADR 0024).
// The person is never named by the path; the library is, because the order is
// one library's.
func WidgetTypeOrderPath(libraryID string) string {
	return "/settings/libraries/" + libraryID + "/widget-type-order"
}

// WidgetTypeOrderResponse is the HTTP DTO of a person's order of one library's
// WidgetTypes: the Version every write of it states, and the IDs of the types
// the person placed, first to last. It holds only the types they moved: the
// rest follow them, by name, and the client merges the two — a type the order
// does not name is not an error. Version 0 with an empty list is a person who
// never arranged this library.
type WidgetTypeOrderResponse struct {
	Version       int         `json:"version"`
	WidgetTypeIDs []uuid.UUID `json:"widget_type_ids"`
}

// SetWidgetTypeOrderRequest is the HTTP DTO of
// PUT /settings/libraries/{library_id}/widget-type-order: the whole order the
// client shows and the Version it read (0 when there was none).
// WidgetTypeIDs is required and always an array: an absent list is 400, and []
// places no type. Repetitions are dropped and the IDs of WidgetTypes the
// library no longer has are tolerated, as the library order's are: an order is
// a view of the list, never an invariant about it (ADR 0024). A stale Version
// is 409, so a newer order is not overwritten silently.
type SetWidgetTypeOrderRequest struct {
	Version       int         `json:"version"`
	WidgetTypeIDs []uuid.UUID `json:"widget_type_ids"`
}

// SceneOrderPath is the path, under PathPrefix, of the order of the Scenes of
// the project with the given ID (task 101): a per-user setting per project,
// stored apart from the Draft whose Scenes it orders (ADR 0024). The person is
// never named by the path; the project is, because the order is one project's.
func SceneOrderPath(projectID string) string {
	return "/settings/projects/" + projectID + "/scene-order"
}

// SceneOrderResponse is the HTTP DTO of a person's order of one project's
// Scenes: the Version every write of it states, and the IDs of the Scenes the
// person placed, first to last. It holds only the Scenes they moved: the rest
// follow them in the server's order, and the client merges the two — a Scene
// the order does not name is not an error. Version 0 with an empty list is a
// person who never arranged this project.
type SceneOrderResponse struct {
	Version  int         `json:"version"`
	SceneIDs []uuid.UUID `json:"scene_ids"`
}

// SetSceneOrderRequest is the HTTP DTO of
// PUT /settings/projects/{project_id}/scene-order: the whole order the client
// shows and the Version it read (0 when there was none). SceneIDs is required
// and always an array: an absent list is 400, and [] places no Scene.
// Repetitions are dropped and the IDs of Scenes the project no longer has are
// tolerated, as the library order's are: an order is a view of the list, never
// an invariant about it (ADR 0024). A stale Version is 409, so a newer order is
// not overwritten silently.
type SetSceneOrderRequest struct {
	Version  int         `json:"version"`
	SceneIDs []uuid.UUID `json:"scene_ids"`
}

// TagOrderPath is the path, under PathPrefix, of the order of the Tags of the
// project with the given ID (task 102): a per-user setting per project, stored
// apart from the Draft whose Tags it orders (ADR 0024). The person is never
// named by the path; the project is, because the order is one project's.
func TagOrderPath(projectID string) string {
	return "/settings/projects/" + projectID + "/tag-order"
}

// TagOrderResponse is the HTTP DTO of a person's order of one project's Tags:
// the Version every write of it states, and the IDs of the Tags the person
// placed, first to last. It holds only the Tags they moved: the rest follow
// them in the server's order, and the client merges the two — a Tag the order
// does not name is not an error. Version 0 with an empty list is a person who
// never arranged this project.
type TagOrderResponse struct {
	Version int         `json:"version"`
	TagIDs  []uuid.UUID `json:"tag_ids"`
}

// SetTagOrderRequest is the HTTP DTO of
// PUT /settings/projects/{project_id}/tag-order: the whole order the client
// shows and the Version it read (0 when there was none). TagIDs is required
// and always an array: an absent list is 400, and [] places no Tag.
// Repetitions are dropped and the IDs of Tags the project no longer has are
// tolerated, as the library order's are: an order is a view of the list, never
// an invariant about it (ADR 0024). A stale Version is 409, so a newer order is
// not overwritten silently.
type SetTagOrderRequest struct {
	Version int         `json:"version"`
	TagIDs  []uuid.UUID `json:"tag_ids"`
}
