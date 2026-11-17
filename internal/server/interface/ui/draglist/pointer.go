package draglist

// InstallPointer starts the pointer drag of the list of prefix whose root
// carries data-<prefix>="rootID" and returns the function that removes it
// (task 82, task 93). A browser's own drag never starts from a touch, and
// go-app exposes no touch or pointer events, so a build without a browser
// installs nothing.
func InstallPointer(prefix, rootID string, onDrop func(from, to int)) func() {
	return installPointer(prefix, rootID, onDrop)
}
