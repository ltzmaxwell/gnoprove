package main

import "testing"

// PANICS: builtin identifiers cannot be shadowed: panic
// The gno it was found on ran it and answered 1.
func TestParameterNamedPanic(t *testing.T) {
	if got := bug(true, func(string) {}); got != 1 {
		t.Fatalf("got %d, want 1", got)
	}
}
