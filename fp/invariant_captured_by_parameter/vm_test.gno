package main

import "testing"

func TestInvariantCapturedByParameter(t *testing.T) {
	if got := Bug(-5); got != -5 {
		t.Fatalf("got %d, want -5", got)
	}
}
