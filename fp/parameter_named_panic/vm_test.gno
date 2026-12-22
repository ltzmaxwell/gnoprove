package main

import "testing"

func TestParameterNamedPanic(t *testing.T) {
	if got := bug(true, func(string) {}); got != 1 {
		t.Fatalf("got %d, want 1", got)
	}
}
