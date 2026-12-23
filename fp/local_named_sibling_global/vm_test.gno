package main

import "testing"

func TestLocalNamedSiblingGlobal(cur realm, t *testing.T) {
	if got := Bug(cross(cur)); got != 0 {
		t.Fatalf("got %d, want 0", got)
	}
}
