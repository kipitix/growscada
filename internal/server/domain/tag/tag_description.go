package tag

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// MaxTagDescriptionLength is the longest TagDescription, in characters (runes)
// after trimming. It is the same limit a WidgetType's description has, and the
// value object is this package's own: a Tag's description is content of the
// Draft, as the type's is (task 102).
const MaxTagDescriptionLength = 500

// TagDescription - optional, free-text description of a Tag: what it measures,
// where it comes from, what to watch for. It is part of the Tag definition and
// therefore content of the Draft: it travels through a saved state, a
// ProjectFile and a Deployment.
//
// An empty description is valid — the Tag simply has none.
// Value Object.
type TagDescription struct {
	text string
}

var _ fmt.Stringer = TagDescription{}

// NewTagDescription creates a TagDescription from a string: the text is
// trimmed of its surrounding space and at most MaxTagDescriptionLength
// characters long.
func NewTagDescription(aText string) (TagDescription, error) {
	trimmed := strings.TrimSpace(aText)
	if n := utf8.RuneCountInString(trimmed); n > MaxTagDescriptionLength {
		return TagDescription{}, fmt.Errorf("tag description must be at most %d characters, got %d", MaxTagDescriptionLength, n)
	}
	return TagDescription{text: trimmed}, nil
}

// NoTagDescription is the description of a Tag that has none.
func NoTagDescription() TagDescription { return TagDescription{} }

// TagDescriptionFromStorage rebuilds a description as stored, skipping the
// length check: the value was validated when it was written. For
// repositories.
func TagDescriptionFromStorage(aText string) TagDescription {
	return TagDescription{text: strings.TrimSpace(aText)}
}

// IsEmpty reports whether the Tag has no description.
func (d TagDescription) IsEmpty() bool { return d.text == "" }

// String implements [fmt.Stringer].
func (d TagDescription) String() string { return d.text }
