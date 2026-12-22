package main

import "testing"

func TestParameterNamedPanic(t *testing.T) {
	if got := run(); got != 1 {
		t.Fatalf("got %d, want 1", got)
	}
}
