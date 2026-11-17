package appdto

import (
	"github.com/google/uuid"
	"github.com/kipitix/growscada/internal/server/domain/library"
)

// InputPort is the application-layer DTO for a WidgetType input port.
type InputPort struct {
	Name        string
	Description string
	TypeHint    string
}

// WidgetType is the application-layer DTO for widget type data: a
// WidgetType of a Library's Draft, at the Draft's Version.
type WidgetType struct {
	ID             uuid.UUID
	LibraryID      uuid.UUID
	Name           string
	Description    string
	HtmlTemplate   string
	Script         string
	ScriptLanguage string
	DefaultWidth   int
	DefaultHeight  int
	InputPorts     []InputPort
	Version        int
}

// WidgetTypeInput holds the fields of a widget type a client creates or
// updates. The widget type's ID and the version an update expects are passed
// separately. A nil Description keeps the type's current one, so an update that
// states only a name does not erase it; a pointer to an empty string clears it.
type WidgetTypeInput struct {
	Name           string
	Description    *string
	HtmlTemplate   string
	Script         string
	ScriptLanguage string
	DefaultWidth   int
	DefaultHeight  int
	InputPorts     []InputPort
}

// NewWidgetType creates a WidgetType DTO from the domain aggregate; version
// is the Version of the Library's Draft.
func NewWidgetType(wt library.WidgetType, version int) WidgetType {
	return WidgetType{
		ID:             wt.ID().UUID(),
		LibraryID:      wt.LibraryID().UUID(),
		Name:           wt.Name().String(),
		Description:    wt.Description().String(),
		HtmlTemplate:   wt.HtmlTemplate().String(),
		Script:         wt.Script().String(),
		ScriptLanguage: wt.ScriptLanguage().String(),
		DefaultWidth:   wt.DefaultSize().Width(),
		DefaultHeight:  wt.DefaultSize().Height(),
		InputPorts:     newInputPorts(wt.InputPorts()),
		Version:        version,
	}
}

func newInputPorts(domainPorts []library.InputPort) []InputPort {
	ports := make([]InputPort, len(domainPorts))
	for i, p := range domainPorts {
		ports[i] = InputPort{
			Name:        p.Name().String(),
			Description: p.Description(),
			TypeHint:    p.TypeHint().String(),
		}
	}
	return ports
}

// WidgetTypeCopy is the application-layer DTO for the copy of a
// WidgetType a saved state holds: no Version, a saved state never changes.
type WidgetTypeCopy struct {
	ID             uuid.UUID
	LibraryID      uuid.UUID
	Name           string
	Description    string
	HtmlTemplate   string
	Script         string
	ScriptLanguage string
	DefaultWidth   int
	DefaultHeight  int
	InputPorts     []InputPort
}

// NewWidgetTypeCopy creates a WidgetTypeCopy DTO from the domain
// value object.
func NewWidgetTypeCopy(wt library.WidgetTypeCopy) WidgetTypeCopy {
	return WidgetTypeCopy{
		ID:             wt.ID().UUID(),
		LibraryID:      wt.LibraryID().UUID(),
		Name:           wt.Name().String(),
		Description:    wt.Description().String(),
		HtmlTemplate:   wt.HtmlTemplate().String(),
		Script:         wt.Script().String(),
		ScriptLanguage: wt.ScriptLanguage().String(),
		DefaultWidth:   wt.DefaultSize().Width(),
		DefaultHeight:  wt.DefaultSize().Height(),
		InputPorts:     newInputPorts(wt.InputPorts()),
	}
}

// NewWidgetTypeCopyList creates a slice of WidgetTypeCopy DTOs.
func NewWidgetTypeCopyList(list []library.WidgetTypeCopy) []WidgetTypeCopy {
	result := make([]WidgetTypeCopy, len(list))
	for i, wt := range list {
		result[i] = NewWidgetTypeCopy(wt)
	}
	return result
}

// NewWidgetTypeList creates a slice of WidgetType DTOs from domain
// aggregates, all at the Version of their Library's Draft.
func NewWidgetTypeList(list []library.WidgetType, version int) []WidgetType {
	result := make([]WidgetType, len(list))
	for i, wt := range list {
		result[i] = NewWidgetType(wt, version)
	}
	return result
}
