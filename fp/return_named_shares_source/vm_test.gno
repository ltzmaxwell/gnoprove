package rns

import "testing"

func TestEditWritesSource(t *testing.T) {
	Edit()
	if got := g.X; got != 9 {
		t.Fatal("got", got, "want 9")
	}
}
