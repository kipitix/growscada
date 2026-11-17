package draglist

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// TestMoved: the arithmetic of a drop moves one ID to a new position and
// refuses anything that moves nothing (task 82).
func TestMoved(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	cases := []struct {
		from, to int
		want     []uuid.UUID
	}{
		{0, 2, []uuid.UUID{b, c, a}},
		{2, 0, []uuid.UUID{c, a, b}},
		{1, 1, nil},
		{-1, 0, nil},
		{0, 3, nil},
		{3, 0, nil},
	}
	for _, tc := range cases {
		if got := Moved([]uuid.UUID{a, b, c}, tc.from, tc.to); !slices.Equal(got, tc.want) {
			t.Errorf("Moved(%d, %d) = %v, want %v", tc.from, tc.to, got, tc.want)
		}
	}
}

// TestCSS_IsScopedByItsPrefix: every rule of a drag names the list's prefix, so
// two lists of the app never touch each other (task 93).
func TestCSS_IsScopedByItsPrefix(t *testing.T) {
	css := CSS("widget-type")
	for _, want := range []string{
		`[data-widget-type] [data-widget-type-row].is-dragging`,
		`[data-widget-type] [data-widget-type-row].is-drop`,
		`[data-widget-type][data-dragging="true"]`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("the drag's CSS lacks %q: %s", want, css)
		}
	}
	if strings.Contains(css, "picker") {
		t.Errorf("the drag's CSS names another list: %s", css)
	}
}
