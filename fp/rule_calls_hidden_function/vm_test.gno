package main

import "testing"

func TestRuleCallsHiddenFunction(t *testing.T) {
	if got := bug(); got != 3 {
		t.Fatalf("got %d, want 3", got)
	}
}
