package library

import (
	"github.com/google/uuid"
	"github.com/maxence-charriere/go-app/v11/pkg/app"
)

// ── Input Data (task 96, task 97) ────────────────────────────────────────────
//
// The Input Data are the test values the preview feeds the ports. They are the
// person's own, not the Draft's content: they live in LocalStorage under one
// key per WidgetType, they never reach the server, and no Draft, saved state,
// ProjectFile or Deployment carries them (ADR 0016). A value of a port the type
// no longer declares is dropped, and a new port starts empty.

// inputDataKey is the LocalStorage key of the Input Data values of a type.
func inputDataKey(id uuid.UUID) string { return "library:inputData:" + id.String() }

// inputDataFieldID names one Input Data field: the type and the port are in it,
// so a field of the type before it never keeps its DOM value (task 97).
func inputDataFieldID(id uuid.UUID, port string) string {
	return "input-data-" + id.String() + "-" + port
}

// loadInputValues fills the Input Data of the open type from LocalStorage,
// keeping only the values of the ports it declares. Switching the type drops
// what the one before it held: the values belong to the type, not to the
// screen.
func (l *Library) loadInputValues() {
	if l.selectedID == uuid.Nil || !l.mounted {
		l.inputValues = nil
		return
	}
	var stored map[string]string
	if err := l.compoCtx.LocalStorage().Get(inputDataKey(l.selectedID), &stored); err != nil {
		l.inputValues = nil
		return
	}
	l.inputValues = l.prunedInputValues(stored)
}

// storeInputValues keeps the Input Data of the open type in LocalStorage; a
// type with no value left forgets its key.
func (l *Library) storeInputValues() {
	if l.selectedID == uuid.Nil || !l.mounted {
		return
	}
	values := l.prunedInputValues(l.inputValues)
	if len(values) == 0 {
		l.compoCtx.LocalStorage().Del(inputDataKey(l.selectedID))
		return
	}
	_ = l.compoCtx.LocalStorage().Set(inputDataKey(l.selectedID), values)
}

// pruneInputValues drops the values of ports the type no longer declares and
// keeps the key in LocalStorage in step.
func (l *Library) pruneInputValues() {
	l.inputValues = l.prunedInputValues(l.inputValues)
	l.storeInputValues()
}

// prunedInputValues returns the values of the ports the type declares now: a
// port that vanished takes its value with it, and an empty result is nil.
func (l *Library) prunedInputValues(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	kept := make(map[string]string, len(l.edit.ports))
	for _, p := range l.edit.ports {
		if v, ok := values[p.Name]; ok {
			kept[p.Name] = v
		}
	}
	if len(kept) == 0 {
		return nil
	}
	return kept
}

// selectedInputValues returns the Input Data values of the open type, keyed by
// port name; nil if none was entered. What the ports do not declare is not
// returned, whatever an older visit left in LocalStorage.
func (l *Library) selectedInputValues() map[string]string {
	return l.prunedInputValues(l.inputValues)
}

// setInputValue keeps the Input Data value of port and updates the preview: it
// writes LocalStorage alone, never the server.
func (l *Library) setInputValue(ctx app.Context, port, value string) {
	if l.selectedID == uuid.Nil {
		return
	}
	if l.inputValues == nil {
		l.inputValues = make(map[string]string, len(l.edit.ports))
	}
	l.inputValues[port] = value
	l.storeInputValues()
	ctx.Update()
}
