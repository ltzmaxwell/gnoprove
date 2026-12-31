package main

import "testing"

// PANICS: builtin identifiers cannot be shadowed: print
// The gno it was found on ran it and answered 7.
func TestParameterNamedPrint(t *testing.T) {
	n := 0
	if got := bug(&n, func(q *int) { *q = 7 }); got != 7 {
		t.Fatalf("got %d, want 7", got)
	}
}
