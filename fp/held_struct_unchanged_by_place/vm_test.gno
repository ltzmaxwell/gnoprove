package hsu

import "testing"

func TestSetChanges(t *testing.T) {
	old := g
	Set()
	if g == old {
		t.Fatal("unchanged")
	}
}
