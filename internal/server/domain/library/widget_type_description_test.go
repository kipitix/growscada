package library

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestNewWidgetTypeDescription_TrimsAndAcceptsEmpty(t *testing.T) {
	empty, err := NewWidgetTypeDescription("")
	if err != nil {
		t.Fatalf("empty description: %v", err)
	}
	if !empty.IsEmpty() {
		t.Errorf("empty description is not empty: %q", empty)
	}

	blank, err := NewWidgetTypeDescription("   ")
	if err != nil {
		t.Fatalf("blank description: %v", err)
	}
	if !blank.IsEmpty() {
		t.Errorf("a description of spaces only must be empty, got %q", blank)
	}

	spaced, err := NewWidgetTypeDescription("  Line pressure  ")
	if err != nil {
		t.Fatalf("description: %v", err)
	}
	if got, want := spaced.String(), "Line pressure"; got != want {
		t.Errorf("description: expected %q, got %q", want, got)
	}
	if spaced.IsEmpty() {
		t.Error("a description with text must not be empty")
	}
}

func TestNewWidgetTypeDescription_RefusesMoreThanMaxLengthCharacters(t *testing.T) {
	longest := strings.Repeat("я", MaxWidgetTypeDescriptionLength)
	if _, err := NewWidgetTypeDescription(longest); err != nil {
		t.Errorf("%d characters must be accepted: %v", MaxWidgetTypeDescriptionLength, err)
	}

	tooLong := strings.Repeat("я", MaxWidgetTypeDescriptionLength+1)
	_, err := NewWidgetTypeDescription(tooLong)
	if err == nil {
		t.Fatalf("%d characters must be refused", MaxWidgetTypeDescriptionLength+1)
	}
	if want := "widget type description must be at most 500 characters, got 501"; err.Error() != want {
		t.Errorf("error: expected %q, got %q", want, err)
	}
}

func TestNewWidgetTypeDescription_CountsRunesNotBytes(t *testing.T) {
	text := strings.Repeat("я", MaxWidgetTypeDescriptionLength)
	if utf8.RuneCountInString(text) != MaxWidgetTypeDescriptionLength || len(text) <= MaxWidgetTypeDescriptionLength {
		t.Fatalf("the fixture must be %d runes and more bytes", MaxWidgetTypeDescriptionLength)
	}
	if _, err := NewWidgetTypeDescription(text); err != nil {
		t.Errorf("the limit is in characters, not bytes: %v", err)
	}
}

func TestWidgetTypeDescriptionFromStorage_SkipsTheLengthCheck(t *testing.T) {
	text := strings.Repeat("x", MaxWidgetTypeDescriptionLength+1)
	stored := WidgetTypeDescriptionFromStorage("  " + text + "  ")
	if got := stored.String(); got != text {
		t.Errorf("FromStorage must trim the text only, got %d characters", utf8.RuneCountInString(got))
	}
}
