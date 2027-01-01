package rns

import "testing"

// The gno it was found on answered 9.
func TestEditWritesSource(t *testing.T) {
	Edit()
	if got := g.X; got != 1 {
		t.Fatal("got", got, "want 1")
	}
}
