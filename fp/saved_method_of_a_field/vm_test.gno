package smfield

import "testing"

func TestP(t *testing.T) {
	if got := P(); got != 9 {
		t.Fatal("got", got, "want", 9)
	}
}
