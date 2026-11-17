package picker

import (
	"github.com/google/uuid"

	"github.com/kipitix/growscada/internal/server/interface/ui/draglist"
)

// Order is the per-user order of the entities of a page and the Version its
// next write states (task 81, task 82): the IDs the person placed, first to
// last, and the Version the store holds them at, 0 for an order never written.
// The arithmetic of a drop is shared with every arranged list (draglist).
type Order = draglist.Order

// reordered returns the IDs of shown with the entity at from moved to to, or
// nil when nothing moves (task 82).
func reordered(shown []Item, from, to int) []uuid.UUID {
	ids := make([]uuid.UUID, len(shown))
	for i, it := range shown {
		ids[i] = it.ID
	}
	return draglist.Moved(ids, from, to)
}
