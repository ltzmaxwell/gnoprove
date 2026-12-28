package uwb

import "testing"

func TestChanges(t *testing.T) {
	before := a || b
	F()
	if (a || b) == before {
		t.Fatal("got unchanged, want changed")
	}
}
