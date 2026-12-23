package main

import "testing"

func TestFloatRuleAny(t *testing.T) {
	zero := 0.0
	if bug(zero / zero) {
		t.Fatal("a NaN equals itself")
	}
}
