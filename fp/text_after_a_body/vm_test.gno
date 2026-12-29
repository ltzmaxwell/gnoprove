package taab

import "testing"

func TestTextAfterABody(t *testing.T) {
	// Pos(0) is 0, and its promise says more than 0.
	if got := F(0); got != 0 {
		t.Fatal("got", got, "want", 0)
	}
}
