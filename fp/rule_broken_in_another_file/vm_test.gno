package rbaf

import "testing"

func TestRuleBrokenInAnotherFile(t *testing.T) {
	before := n
	Down()
	if got := before - n; got != 1 {
		t.Fatal("got", got, "want", 1)
	}
}
