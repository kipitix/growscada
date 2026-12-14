package uiutil

import (
	"strings"
	"testing"
)

func TestPresenceAuthorsCollapseAndSummary(t *testing.T) {
	authors := PresenceAuthors([]string{"Bob", "Ada", "Ada", ""})
	if len(authors) != 2 || authors[0].Name != "Ada" || authors[0].Count != 2 || authors[1].Name != "Bob" || authors[1].Count != 1 {
		t.Fatalf("authors = %+v", authors)
	}
	if got := PresenceSummary(authors); got != "Ada ×2, Bob" {
		t.Errorf("summary = %q", got)
	}
	many := PresenceAuthors([]string{"A", "B", "C", "D", "E"})
	if got := PresenceSummary(many); got != "A, B, C +2" {
		t.Errorf("summary of five = %q", got)
	}
	if PresenceSummary(nil) != "" {
		t.Error("empty summary is not empty")
	}
	if got := PresenceCount(authors); got != 3 {
		t.Errorf("PresenceCount = %d, want 3 sessions", got)
	}
	if got := PresenceCount([]PresenceAuthor{{Name: "Solo"}}); got != 1 {
		t.Errorf("PresenceCount of an uncounted author = %d, want 1", got)
	}
}

func TestAuthorColorIsStableAndNameDependent(t *testing.T) {
	if AuthorColor("Ada") != AuthorColor("Ada") {
		t.Error("author colour is not stable")
	}
	if AuthorColor("Ada") == AuthorColor("Bob") {
		t.Error("different names got the same colour")
	}
	if !strings.HasPrefix(AuthorColor("Ada"), "hsl(") {
		t.Errorf("colour %q is not HSL", AuthorColor("Ada"))
	}
}
