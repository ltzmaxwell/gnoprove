package main

import "testing"

func TestParameterNamedPrint(t *testing.T) {
	if got := run(); got != 7 {
		t.Fatalf("got %d, want 7", got)
	}
}
