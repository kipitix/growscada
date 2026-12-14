package uiutil

import (
	"fmt"
	"sort"
)

// PresenceAuthor is one author of a live or historical highlight: the name and
// how many sessions of that author are on the same object (one in History,
// possibly several tabs in Operation).
type PresenceAuthor struct {
	Name  string
	Count int
}

// PresenceAuthors summarizes names into one entry per author with a count,
// sorted by name for a stable stack.
func PresenceAuthors(names []string) []PresenceAuthor {
	counts := make(map[string]int)
	for _, name := range names {
		if name == "" {
			continue
		}
		counts[name]++
	}
	authors := make([]PresenceAuthor, 0, len(counts))
	for name, count := range counts {
		authors = append(authors, PresenceAuthor{Name: name, Count: count})
	}
	sort.Slice(authors, func(i, j int) bool { return authors[i].Name < authors[j].Name })
	return authors
}

// PresenceCount is the number of active sessions in the stack, counting every
// tab of a repeated author; a hand-built author with no count counts once.
func PresenceCount(authors []PresenceAuthor) int {
	total := 0
	for _, author := range authors {
		if author.Count < 1 {
			total++
			continue
		}
		total += author.Count
	}
	return total
}

// PresenceSummary is the stack text: up to three authors, a repeated author
// with its count (Ada ×2), and "+N" for the authors beyond the third. Empty
// when there is none.
func PresenceSummary(authors []PresenceAuthor) string {
	if len(authors) == 0 {
		return ""
	}
	shown := authors
	extra := 0
	if len(shown) > 3 {
		extra = len(shown) - 3
		shown = shown[:3]
	}
	text := ""
	for i, author := range shown {
		if i > 0 {
			text += ", "
		}
		text += author.Name
		if author.Count > 1 {
			text += fmt.Sprintf(" ×%d", author.Count)
		}
	}
	if extra > 0 {
		text += fmt.Sprintf(" +%d", extra)
	}
	return text
}

// AuthorColor derives a stable colour from an author's name: the same person
// keeps the same colour across highlights and sessions. It is an HSL colour
// with a fixed saturation and lightness so it stays readable on both themes.
func AuthorColor(name string) string {
	var hash uint32 = 2166136261
	for i := 0; i < len(name); i++ {
		hash ^= uint32(name[i])
		hash *= 16777619
	}
	hue := hash % 360
	return fmt.Sprintf("hsl(%d, 65%%, 45%%)", hue)
}
