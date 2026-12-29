package tcoal143

import "testing"

func TestTwoClausesOnALine(t *testing.T) {
	if got := F(); got != 7 {
		t.Fatal("got", got, "want", 7)
	}
}
