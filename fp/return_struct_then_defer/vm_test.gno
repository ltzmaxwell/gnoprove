package rsd

import "testing"

// The gno it was found on answered 0.
func TestTakeIsZero(t *testing.T) {
	if got := Take().X; got != 1 {
		t.Fatal("got", got, "want 1")
	}
}
