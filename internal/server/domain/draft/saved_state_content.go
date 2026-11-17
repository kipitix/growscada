package draft

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/google/uuid"

	projectv0 "github.com/kipitix/growscada/contract/project/v0"
	"github.com/kipitix/growscada/internal/server/domain/id"
	"github.com/kipitix/growscada/internal/server/domain/library"
)

// savedStateContentFormatVersion is the version of the internal encoding of a
// saved state's content: like the outbox payload and a DraftChange, it is not a
// contract, and a change of the shape keeps reading the previous format until
// no saved state of it is left.
const savedStateContentFormatVersion = 1

// SavedStateContent is the immutable snapshot a saved state holds: the
// canonical ProjectFile of a Project's Draft, or the copies of a Library's
// Draft WidgetTypes — exactly one of them. It is stored encoded
// (SavedStateContent implements [json.Marshaler]) and is never changed: a saved
// state is a point of history.
type SavedStateContent struct {
	projectFile *projectv0.ProjectFile
	widgetTypes []library.WidgetTypeCopy
}

// NewProjectSavedStateContent returns the content of a Project's saved state
// over the canonical ProjectFile the Draft's builder assembled.
func NewProjectSavedStateContent(file projectv0.ProjectFile) SavedStateContent {
	return SavedStateContent{projectFile: &file}
}

// NewLibrarySavedStateContent returns the content of a Library's saved state
// over the copies of its Draft's WidgetTypes.
func NewLibrarySavedStateContent(widgetTypes []library.WidgetTypeCopy) SavedStateContent {
	return SavedStateContent{widgetTypes: slices.Clone(widgetTypes)}
}

// IsProject reports whether the content is a Project's.
func (c SavedStateContent) IsProject() bool { return c.projectFile != nil }

// IsLibrary reports whether the content is a Library's.
func (c SavedStateContent) IsLibrary() bool { return c.projectFile == nil && c.widgetTypes != nil }

// ProjectFile returns the content's ProjectFile; false for a Library's
// content.
func (c SavedStateContent) ProjectFile() (projectv0.ProjectFile, bool) {
	if c.projectFile == nil {
		return projectv0.ProjectFile{}, false
	}
	return *c.projectFile, true
}

// WidgetTypes returns the content's WidgetTypes; false for a Project's
// content.
func (c SavedStateContent) WidgetTypes() ([]library.WidgetTypeCopy, bool) {
	if c.projectFile != nil {
		return nil, false
	}
	return slices.Clone(c.widgetTypes), true
}

// savedStateContentDocument is the stored form of a SavedStateContent.
type savedStateContentDocument struct {
	Format      int                      `json:"format"`
	Kind        string                   `json:"kind"`
	ProjectFile *projectv0.ProjectFile   `json:"project_file,omitempty"`
	WidgetTypes []widgetTypeCopyDocument `json:"widget_types,omitempty"`
}

// widgetTypeCopyDocument is the stored form of a WidgetTypeCopy: the field
// names are the stored form of a saved state.
type widgetTypeCopyDocument struct {
	ID             uuid.UUID           `json:"id"`
	LibraryID      uuid.UUID           `json:"library_id"`
	Name           string              `json:"name"`
	Description    string              `json:"description"`
	HtmlTemplate   string              `json:"html_template"`
	Script         string              `json:"script"`
	ScriptLanguage string              `json:"script_language"`
	DefaultWidth   int                 `json:"default_width"`
	DefaultHeight  int                 `json:"default_height"`
	InputPorts     []inputPortDocument `json:"input_ports"`
}

// inputPortDocument is the stored form of one InputPort.
type inputPortDocument struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	TypeHint    string `json:"type_hint"`
}

// MarshalJSON encodes the content with the format version and the kind, so a
// reader needs no scope to decode it.
func (c SavedStateContent) MarshalJSON() ([]byte, error) {
	doc := savedStateContentDocument{Format: savedStateContentFormatVersion}
	switch {
	case c.projectFile != nil:
		doc.Kind = "project"
		doc.ProjectFile = c.projectFile
	case c.widgetTypes != nil:
		doc.Kind = "library"
		doc.WidgetTypes = make([]widgetTypeCopyDocument, len(c.widgetTypes))
		for i, wt := range c.widgetTypes {
			ports := wt.InputPorts()
			rows := make([]inputPortDocument, len(ports))
			for j, p := range ports {
				rows[j] = inputPortDocument{
					Name: p.Name().String(), Description: p.Description(), TypeHint: p.TypeHint().String(),
				}
			}
			doc.WidgetTypes[i] = widgetTypeCopyDocument{
				ID:             wt.ID().UUID(),
				LibraryID:      wt.LibraryID().UUID(),
				Name:           wt.Name().String(),
				Description:    wt.Description().String(),
				HtmlTemplate:   wt.HtmlTemplate().String(),
				Script:         wt.Script().String(),
				ScriptLanguage: wt.ScriptLanguage().String(),
				DefaultWidth:   wt.DefaultSize().Width(),
				DefaultHeight:  wt.DefaultSize().Height(),
				InputPorts:     rows,
			}
		}
	default:
		return nil, fmt.Errorf("cannot encode saved state content: it holds neither a project file nor widget types")
	}
	encoded, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("cannot encode saved state content: %w", err)
	}
	return encoded, nil
}

// UnmarshalJSON decodes the content as MarshalJSON wrote it. A format this
// build does not know is an error: a saved state is history, never guessed.
func (c *SavedStateContent) UnmarshalJSON(data []byte) error {
	var doc savedStateContentDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("cannot decode saved state content: %w", err)
	}
	if doc.Format != savedStateContentFormatVersion {
		return fmt.Errorf("saved state content format %d is not the supported %d", doc.Format, savedStateContentFormatVersion)
	}
	switch doc.Kind {
	case "project":
		if doc.ProjectFile == nil {
			return fmt.Errorf("cannot decode saved state content: kind %q without a project file", doc.Kind)
		}
		*c = NewProjectSavedStateContent(*doc.ProjectFile)
		return nil
	case "library":
		types := make([]library.WidgetTypeCopy, len(doc.WidgetTypes))
		for i, row := range doc.WidgetTypes {
			ports := make([]library.InputPort, len(row.InputPorts))
			for j, p := range row.InputPorts {
				name, err := library.NewInputPortNameFromStorage(p.Name)
				if err != nil {
					return fmt.Errorf("cannot decode saved state content: input port %q: %w", p.Name, err)
				}
				hint, err := library.NewPortTypeHint(p.TypeHint)
				if err != nil {
					return fmt.Errorf("cannot decode saved state content: input port %q: %w", p.Name, err)
				}
				ports[j] = library.NewInputPort(name, p.Description, hint)
			}
			name, err := library.NewWidgetTypeName(row.Name)
			if err != nil {
				return fmt.Errorf("cannot decode saved state content: widget type %s: %w", row.ID, err)
			}
			html, err := library.NewHtmlTemplate(row.HtmlTemplate)
			if err != nil {
				return fmt.Errorf("cannot decode saved state content: widget type %s: %w", row.ID, err)
			}
			script, err := library.NewScript(row.Script)
			if err != nil {
				return fmt.Errorf("cannot decode saved state content: widget type %s: %w", row.ID, err)
			}
			language, err := library.NewScriptLanguage(row.ScriptLanguage)
			if err != nil {
				return fmt.Errorf("cannot decode saved state content: widget type %s: %w", row.ID, err)
			}
			size, err := library.NewSize(row.DefaultWidth, row.DefaultHeight)
			if err != nil {
				return fmt.Errorf("cannot decode saved state content: widget type %s: %w", row.ID, err)
			}
			copied, err := library.NewWidgetTypeCopy(
				id.NewID(id.IDWithUUID[library.WidgetType](row.ID)),
				id.NewID(id.IDWithUUID[library.Library](row.LibraryID)),
				name, library.WidgetTypeDescriptionFromStorage(row.Description), html, script, language, size, ports,
			)
			if err != nil {
				return fmt.Errorf("cannot decode saved state content: widget type %s: %w", row.ID, err)
			}
			types[i] = copied
		}
		*c = NewLibrarySavedStateContent(types)
		return nil
	default:
		return fmt.Errorf("cannot decode saved state content: unknown kind %q", doc.Kind)
	}
}
