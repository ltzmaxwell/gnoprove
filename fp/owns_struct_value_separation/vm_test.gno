package c

import "testing"

func TestAliasIsTwo(t *testing.T) {
	n := 0
	if got := Alias(PQ{P: &n, Q: &n}); got != 2 {
		t.Fatal("Alias returned", got, "want 2")
	}
	m := 0
	if got := AliasNested(Outer{In: PQ{P: &m, Q: &m}}); got != 2 {
		t.Fatal("AliasNested returned", got, "want 2")
	}
}
