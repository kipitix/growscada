package uiutil

// BoolAttr renders a boolean the way HTML reads it: "true" or "false". It is
// what ARIA and a boolean attribute of the page take (task 82).
func BoolAttr(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

// FlagAttr renders a boolean the way a CSS selector reads it: "1" or "0". A
// data attribute of "true" is encoded as a bare attribute, which a selector
// cannot match by value, so the marks a page styles or counts carry this
// spelling (task 82, task 93).
func FlagAttr(v bool) string {
	if v {
		return "1"
	}
	return "0"
}
