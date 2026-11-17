package apiv0

import (
	"github.com/google/uuid"
)

// InputPort is a WidgetType's input port. An empty TypeHint accepts any
// TagType.
type InputPort struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	TypeHint    string `json:"type_hint"`
}

// WidgetTypeResponse is the HTTP DTO for representing a widget type of a
// library's Draft in API responses. Description is the type's optional
// description, part of its definition (task 94).
type WidgetTypeResponse struct {
	ID             uuid.UUID   `json:"id"`
	LibraryID      uuid.UUID   `json:"library_id"`
	Name           string      `json:"name"`
	Description    string      `json:"description,omitempty"`
	HtmlTemplate   string      `json:"html_template"`
	Script         string      `json:"script"`
	ScriptLanguage string      `json:"script_language"`
	DefaultWidth   int         `json:"default_width"`
	DefaultHeight  int         `json:"default_height"`
	InputPorts     []InputPort `json:"input_ports"`
	Version        int         `json:"version"`
}

// GetWidgetTypesResponse is the HTTP DTO for a list of widget types.
type GetWidgetTypesResponse struct {
	WidgetTypes []WidgetTypeResponse `json:"widget_types"`
}

// CreateWidgetTypeRequest is the HTTP DTO for creating a widget type.
// Version must be the Version of the library's Draft the client saw.
// Description is optional: an empty one is a type that has none.
type CreateWidgetTypeRequest struct {
	Version        int         `json:"version"`
	Name           string      `json:"name"`
	Description    string      `json:"description,omitempty"`
	HtmlTemplate   string      `json:"html_template"`
	Script         string      `json:"script"`
	ScriptLanguage string      `json:"script_language"`
	DefaultWidth   int         `json:"default_width"`
	DefaultHeight  int         `json:"default_height"`
	InputPorts     []InputPort `json:"input_ports"`
}

// CreateWidgetTypeResponse is the HTTP DTO for a creation response.
// Version is the Draft's new Version, the one its next write states.
type CreateWidgetTypeResponse struct {
	ID      uuid.UUID `json:"id"`
	Version int       `json:"version"`
}

// UpdateWidgetTypeRequest is the HTTP DTO for updating a widget type.
// Version must be the Version of the library's Draft the client saw. An absent
// Description keeps the current one, so a client that sends only a name does
// not erase it; an empty string clears it (task 94).
type UpdateWidgetTypeRequest struct {
	Name           string      `json:"name"`
	Description    *string     `json:"description,omitempty"`
	HtmlTemplate   string      `json:"html_template"`
	Script         string      `json:"script"`
	ScriptLanguage string      `json:"script_language"`
	DefaultWidth   int         `json:"default_width"`
	DefaultHeight  int         `json:"default_height"`
	InputPorts     []InputPort `json:"input_ports"`
	Version        int         `json:"version"`
}

// UpdateWidgetTypeResponse is the HTTP DTO for an update response: the
// Draft's new Version.
type UpdateWidgetTypeResponse struct {
	Version int `json:"version"`
}

// WidgetTypeCopyResponse is the HTTP DTO of the copy of a WidgetType a saved
// state or a ProjectFile holds: its definition under the WidgetType's ID, with
// no version — a saved state never changes. A Widget's type_id names one.
// Description is the type's optional description, part of the definition
// (task 94).
type WidgetTypeCopyResponse struct {
	ID             uuid.UUID   `json:"id"`
	LibraryID      uuid.UUID   `json:"library_id"`
	Name           string      `json:"name"`
	Description    string      `json:"description,omitempty"`
	HtmlTemplate   string      `json:"html_template"`
	Script         string      `json:"script"`
	ScriptLanguage string      `json:"script_language"`
	DefaultWidth   int         `json:"default_width"`
	DefaultHeight  int         `json:"default_height"`
	InputPorts     []InputPort `json:"input_ports"`
}

// GetImportedWidgetTypesResponse is the HTTP DTO of GET
// /projects/{id}/widget-types: the WidgetTypes of every saved state the project
// imports, grouped by library in the order the imports were added (task 85_6).
type GetImportedWidgetTypesResponse struct {
	WidgetTypes []WidgetTypeCopyResponse `json:"widget_types"`
}
