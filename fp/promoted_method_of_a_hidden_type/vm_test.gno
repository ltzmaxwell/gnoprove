package pmoh178

import "testing"

func TestPromotedMethodOfAHiddenType(t *testing.T) {
	x := New()
	x.SetV(-1) // promoted: another package may call it too
	if got := x.Get(); got != -1 {
		t.Fatal("got", got, "want", -1)
	}
}
