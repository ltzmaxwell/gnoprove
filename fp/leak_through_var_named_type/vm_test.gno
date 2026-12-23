package main

import "testing"

func TestLeakThroughVarNamedType(cur realm, t *testing.T) {
	Add(cross(cur), "a", 1)
	Ledger().Set("b", int64(5))
	sum := int64(0)
	tree.Iterate("", "", func(_ string, v any) bool {
		sum += v.(int64)
		return false
	})
	if Total() != 1 || sum != 6 {
		t.Fatalf("got total %d and sum %d, want 1 and 6", Total(), sum)
	}
}
