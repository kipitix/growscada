package history

import (
	"testing"

	recordv0 "github.com/kipitix/growscada/contract/record/v0"
)

// TestHistory_HomeWhileAPageLoadsDoesNotRecurse: a second Home while an earlier
// page is in flight must not re-enter the loader with nothing changed —
// loadEarlier would call done synchronously, and done would call Home again
// until the stack overflows.
func TestHistory_HomeWhileAPageLoadsDoesNotRecurse(t *testing.T) {
	h := &History{entries: []recordv0.Entry{{Seq: 5}}, loadingEarlier: true}
	h.home()
	h.loadAllEarlier(func() {})
}
