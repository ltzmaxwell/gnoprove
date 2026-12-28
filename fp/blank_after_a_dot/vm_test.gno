package blad184

import "testing"

func TestBlankAfterADot(t *testing.T) {
	got := F(func(x *T) { x.K = 1 })
	if got != 1 {
		t.Fatal("got", got, "want", 1)
	}
}
