package trtt138

import "testing"

func TestTypeRuleTwinType(t *testing.T) {
	x := &T{}
	(*U)(x).Set(5)
	if got := Look(x); got != 5 {
		t.Fatal("got", got, "want", 5)
	}
}
