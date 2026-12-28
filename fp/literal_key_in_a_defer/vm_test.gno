package lkid

import "testing"

func TestLiteralKeyInADefer(t *testing.T) {
	if got := D(); got != 9 {
		t.Fatal("got", got, "want", 9)
	}
}
