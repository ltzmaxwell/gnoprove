package traho137

import "testing"

func TestTypeRuleAddressHandedOut(t *testing.T) {
	x := &T{}
	*x.P() = 5
	if got := Look(x); got != 5 {
		t.Fatal("got", got, "want", 5)
	}
}
