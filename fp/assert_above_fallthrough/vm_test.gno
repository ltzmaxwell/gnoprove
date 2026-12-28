package aaf140

import "testing"

func TestAssertAboveFallthrough(t *testing.T) {
	if got := F(7); got != 7 {
		t.Fatal("got", got, "want", 7)
	}
}
