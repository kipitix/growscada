package library

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// MaxWidgetTypeDescriptionLength is the longest WidgetTypeDescription, in
// characters (runes) after trimming. It is the same limit a Project's and a
// Library's description has (description.MaxLength); the value object is this
// package's own, because a WidgetType's description is content of the Draft,
// while theirs is an attribute of the aggregate (task 94).
const MaxWidgetTypeDescriptionLength = 500

// WidgetTypeDescription - optional, free-text description of a WidgetType: what
// the widget is for, so a list of types says what each one is without opening
// it.
//
// Unlike the Description of a Project or a Library, it is part of the type's
// definition and therefore content of the Draft: it travels with the entity
// through a saved state, a WidgetTypeCopy, a ProjectFile and a Deployment. An
// empty description is valid — the type simply has none.
// Value Object.
type WidgetTypeDescription struct {
	text string
}

var _ fmt.Stringer = WidgetTypeDescription{}

// NewWidgetTypeDescription creates a WidgetTypeDescription from a string: the
// text is trimmed of its surrounding space and at most
// MaxWidgetTypeDescriptionLength characters long.
func NewWidgetTypeDescription(aText string) (WidgetTypeDescription, error) {
	trimmed := strings.TrimSpace(aText)
	if n := utf8.RuneCountInString(trimmed); n > MaxWidgetTypeDescriptionLength {
		return WidgetTypeDescription{}, fmt.Errorf("widget type description must be at most %d characters, got %d", MaxWidgetTypeDescriptionLength, n)
	}
	return WidgetTypeDescription{text: trimmed}, nil
}

// NoWidgetTypeDescription is the description of a type that has none.
func NoWidgetTypeDescription() WidgetTypeDescription { return WidgetTypeDescription{} }

// WidgetTypeDescriptionFromStorage rebuilds a description as stored, skipping
// the length check: the value was validated when it was written. For
// repositories.
func WidgetTypeDescriptionFromStorage(aText string) WidgetTypeDescription {
	return WidgetTypeDescription{text: strings.TrimSpace(aText)}
}

// IsEmpty reports whether the type has no description.
func (d WidgetTypeDescription) IsEmpty() bool { return d.text == "" }

// String implements [fmt.Stringer].
func (d WidgetTypeDescription) String() string { return d.text }
