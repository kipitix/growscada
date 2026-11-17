// Package draglist is the machinery a list of rows a person arranges shares:
// the arithmetic of a drop, the pointer gesture of a phone and the styles the
// drag draws with (task 82, task 93; ADR 0024).
//
// A page marks its rows with data attributes built from one prefix: the root
// carries data-<prefix>, the scrolling list data-<prefix>-rows, every row
// data-<prefix>-row and the handle it is dragged by data-<prefix>-grip. The
// page renders its own rows and moves them itself; this package only moves
// IDs and reports a drop's two positions.
package draglist

import (
	"slices"

	"github.com/google/uuid"
)

// Order is the per-user order of a list's entities and the Version its next
// write states (task 81, task 82): the IDs the person placed, first to last,
// and the Version the store holds them at, 0 for an order never written.
type Order struct {
	IDs     []uuid.UUID
	Version int
}

// Moved returns ids with the entity at from moved to to, or nil when nothing
// moves. The arithmetic of a drop lives here, pure, so it is tested without a
// browser, and the browser's gesture only reports two positions (task 82).
func Moved(ids []uuid.UUID, from, to int) []uuid.UUID {
	if from == to || from < 0 || to < 0 || from >= len(ids) || to >= len(ids) {
		return nil
	}
	moved := slices.Clone(ids)
	item := moved[from]
	moved = slices.Delete(moved, from, from+1)
	moved = slices.Insert(moved, to, item)
	return moved
}

// CSS is the style of a drag in the list of prefix: the row lifted from the
// list, the row a drop would land on and, while a drag is in flight, the hint
// over the row under the pointer (task 82). Every rule is scoped by
// data-<prefix>, so the lists of the app never touch each other.
func CSS(prefix string) string {
	root := "[data-" + prefix + "]"
	row := "[data-" + prefix + "-row]"
	return root + " " + row + ".is-dragging {\n" +
		"\topacity: 0.55;\n" +
		"\toutline: 1px dashed var(--accent);\n" +
		"}\n" +
		root + " " + row + ".is-drop {\n" +
		"\tbox-shadow: inset 0 2px 0 var(--accent);\n" +
		"}\n" +
		root + "[data-dragging=\"true\"] " + row + ":hover {\n" +
		"\tbox-shadow: inset 0 2px 0 var(--accent);\n" +
		"}\n"
}
