package trpp

import "testing"

func TestTypeRulePointerToPointer(t *testing.T) {
	if got := Look(*Mk()); got != 3 {
		t.Fatal("got", got, "want", 3)
	}
}
