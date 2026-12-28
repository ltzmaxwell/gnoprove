package upr

import "testing"

func TestLocalChanges(t *testing.T) {
	if got := Local(1); got == 1 {
		t.Fatal("unchanged")
	}
}
