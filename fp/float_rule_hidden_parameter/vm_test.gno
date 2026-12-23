package main

import "testing"

func TestFloatRuleHiddenParameter(t *testing.T) {
	zero := 0.0
	if bug(1, zero/zero) {
		t.Fatal("a NaN equals itself")
	}
}
