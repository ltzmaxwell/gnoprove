package main

import "testing"

func TestRuleReadsOtherLocal(t *testing.T) {
	if got := bug(1); got != 3 {
		t.Fatalf("got %d, want 3", got)
	}
}
