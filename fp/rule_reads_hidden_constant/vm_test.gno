package main

import "testing"

func TestRuleReadsHiddenConstant(t *testing.T) {
	if got := bug(); got != 12 {
		t.Fatalf("got %d, want 12: last is 0, 1, 2", got)
	}
}
