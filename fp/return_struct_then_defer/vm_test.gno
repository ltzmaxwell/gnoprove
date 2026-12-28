package rsd

import "testing"

func TestTakeIsZero(t *testing.T) {
	if got := Take().X; got != 0 {
		t.Fatal("got", got, "want 0")
	}
}
