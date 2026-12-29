package lkiv

import "testing"

func TestLiteralKeyIsAVariable(t *testing.T) {
	_, r := G()
	if got := r; got != 1 {
		t.Fatal("got", got, "want", 1)
	}
}
