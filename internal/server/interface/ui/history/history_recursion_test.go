package history

import (
	"testing"

	recordv0 "github.com/kipitix/growscada/contract/record/v0"
)

// TestHistory_HomeWhileAPageLoadsDoesNotRecurse: a second Home while an earlier
// page is in flight used to re-enter the loader with nothing changed —
// loadEarlier called done synchronously, and done called Home again until the
// stack overflowed.
func TestHistory_HomeWhileAPageLoadsDoesNotRecurse(t *testing.T) {
	h := &History{entries: []recordv0.Entry{{Seq: 5}}, loadingEarlier: true}
	h.home()
	h.loadAllEarlier(func() {})
}
