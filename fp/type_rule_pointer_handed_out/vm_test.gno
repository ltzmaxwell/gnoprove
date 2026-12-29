package trph

import "testing"

func TestTypeRulePointerHandedOut(t *testing.T) {
	x := New()
	*x.P() = 3
	if got := x.Get(); got != 3 {
		t.Fatal("got", got, "want", 3)
	}
}
