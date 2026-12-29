package rfib179

import "testing"

func TestRuleFieldInBrackets(t *testing.T) {
	x := &T{}
	*x.P() = -1
	got := x.Get()
	if got != -1 {
		t.Fatal("got", got, "want", -1)
	}
}
