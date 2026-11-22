package apiv0

import (
	"github.com/google/uuid"
)

// Name filters of GET /tags; at most one may be given.
const (
	// TagsQueryName selects the tag with this exact name, unique within the
	// project.
	TagsQueryName = "name"
	// TagsQueryNamePattern selects tags whose whole name matches a wildcard
	// pattern ("*" any sequence, "?" one character).
	TagsQueryNamePattern = "name_pattern"
	// TagsQueryNameRegex selects tags whose name matches a Go (RE2) regular
	// expression anywhere.
	TagsQueryNameRegex = "name_regex"
)

// TagResponse is the HTTP DTO for representing a tag in API responses: its
// definition (name, description, supplier, type, version) with its state
// (value, quality, seq, written_at). Version is the Version of the Project's
// Draft, the same in every content entity of one response (ADR 0016); Seq is
// the Journal position of the latest change of the state, so of two states of
// one tag the one with the greater Seq is the newer. Until a supplier writes,
// a tag's state is its type's zero value with quality bad, Seq is 0, below
// every change's, and WrittenAt is absent. WrittenAt (RFC 3339) is when the
// state was last written, changed or not: a Device whose value repeats stays
// visibly alive without a Journal entry (ADR 0019).
//
// Description is the tag's optional description, part of its definition
// (task 102); it is empty when the tag has none. SupplierDeviceID is the
// Device that supplies the tag's values; it is absent when people write the
// tag.
type TagResponse struct {
	ID               uuid.UUID  `json:"id"`
	Name             string     `json:"name"`
	Description      string     `json:"description,omitempty"`
	Type             string     `json:"type"`
	SupplierDeviceID *uuid.UUID `json:"supplier_device_id,omitempty"`
	Value            string     `json:"value"`
	Quality          string     `json:"quality"`
	Version          int        `json:"version"`
	Seq              int64      `json:"seq"`
	WrittenAt        *string    `json:"written_at,omitempty"`
}

// GetTagsResponse is the HTTP DTO for a list of tags response.
type GetTagsResponse struct {
	Tags []TagResponse `json:"tags"`
}

// CreateTagRequest is the HTTP DTO for a tag creation request: the tag's
// definition and the Version of the Draft the client saw (ADR 0016). Its
// state starts as its type's zero value with quality bad. Description is
// optional; SupplierDeviceID is the Device that supplies the tag and is
// absent when people write it (task 102).
type CreateTagRequest struct {
	Name             string     `json:"name"`
	Description      string     `json:"description,omitempty"`
	Type             string     `json:"type"`
	SupplierDeviceID *uuid.UUID `json:"supplier_device_id,omitempty"`
	Version          int        `json:"version"`
}

// CreateTagResponse is the HTTP DTO for a tag creation response.
type CreateTagResponse struct {
	ID uuid.UUID `json:"id"`
}

// UpdateTagDefinitionRequest is the HTTP DTO of
// PUT /projects/{project_id}/tags/{tag_id}: the whole definition the client
// shows and the Version of the Draft it read (ADR 0016, task 102). An empty
// Description clears the tag's description; an absent SupplierDeviceID makes
// people the tag's supplier. Version is required.
type UpdateTagDefinitionRequest struct {
	Name             string     `json:"name"`
	Description      string     `json:"description,omitempty"`
	Type             string     `json:"type"`
	SupplierDeviceID *uuid.UUID `json:"supplier_device_id,omitempty"`
	Version          int        `json:"version"`
}

// UpdateTagDefinitionResponse is the HTTP DTO of a tag definition update
// response: the Draft's Version after the change.
type UpdateTagDefinitionResponse struct {
	Version int `json:"version"`
}

// UpdateTagRequest is the HTTP DTO for a tag value update request. It states
// no version: a tag's state has a single writer, and the latest write wins.
type UpdateTagRequest struct {
	Value   string `json:"value"`
	Quality string `json:"quality"`
}

// UpdateTagResponse is the HTTP DTO for a tag value update response: the Seq
// of the state — the one the write took, or the previous one when the value
// and Quality did not change — and when it was last written. A write that
// changes nothing publishes no tag_updated (ADR 0019).
type UpdateTagResponse struct {
	Seq       int64   `json:"seq"`
	WrittenAt *string `json:"written_at,omitempty"`
}
