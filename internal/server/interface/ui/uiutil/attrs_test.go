package uiutil

import "testing"

// TestBoolAttr_AndFlagAttr_SpellABooleanForTheirReader: ARIA and a boolean
// attribute take "true"/"false", while a selector needs "1"/"0" — go-app writes
// a "true" data attribute as a bare one, which cannot be matched by value
// (task 82, task 93).
func TestBoolAttr_AndFlagAttr_SpellABooleanForTheirReader(t *testing.T) {
	for _, tc := range []struct {
		v    bool
		bool string
		flag string
	}{
		{v: true, bool: "true", flag: "1"},
		{v: false, bool: "false", flag: "0"},
	} {
		if got := BoolAttr(tc.v); got != tc.bool {
			t.Errorf("BoolAttr(%v) = %q, want %q", tc.v, got, tc.bool)
		}
		if got := FlagAttr(tc.v); got != tc.flag {
			t.Errorf("FlagAttr(%v) = %q, want %q", tc.v, got, tc.flag)
		}
	}
}
