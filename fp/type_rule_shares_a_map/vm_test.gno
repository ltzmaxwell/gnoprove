package trsm

import "testing"

func TestTypeRuleSharesAMap(t *testing.T) {
	x := New()
	c := *x
	c.Put("a")
	if got := x.Diff(); got != 1 {
		t.Fatal("got", got, "want", 1)
	}
}
