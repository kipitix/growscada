//go:build !(js && wasm)

package draglist

// installPointer installs nothing where there is no browser: the pointer drag
// of a phone's list is a browser gesture (task 82).
func installPointer(prefix, rootID string, onDrop func(from, to int)) func() {
	return func() {}
}
