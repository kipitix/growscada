package tag

import (
	"strings"
	"testing"
)

func TestNewTagDescription_TrimsAndAcceptsEmpty(t *testing.T) {
	description, err := NewTagDescription("  pressure at the pump  ")
	if err != nil {
		t.Fatalf("NewTagDescription: %v", err)
	}
	if got, want := description.String(), "pressure at the pump"; got != want {
		t.Errorf("Description = %q, want %q", got, want)
	}
	empty, err := NewTagDescription("   ")
	if err != nil || !empty.IsEmpty() {
		t.Errorf("a blank description: %q, %v", empty, err)
	}
}

func TestNewTagDescription_RefusesMoreThanMaxLengthCharacters(t *testing.T) {
	if _, err := NewTagDescription(strings.Repeat("ж", MaxTagDescriptionLength+1)); err == nil {
		t.Error("expected an error for a too long description, got nil")
	}
	if _, err := NewTagDescription(strings.Repeat("ж", MaxTagDescriptionLength)); err != nil {
		t.Errorf("a description of the limit: %v", err)
	}
}

func TestTagDescriptionFromStorage_SkipsTheLengthCheck(t *testing.T) {
	description := TagDescriptionFromStorage("  " + strings.Repeat("x", MaxTagDescriptionLength+10) + "  ")
	if description.IsEmpty() {
		t.Error("a stored description was dropped")
	}
}
