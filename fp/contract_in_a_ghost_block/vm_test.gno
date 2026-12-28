package ciagbz

import "testing"

func TestF(t *testing.T) {
	if got := F(); got != 7 {
		t.Fatal("got", got, "want", 7)
	}
}
