package sloarz

import "testing"

func TestSlot(t *testing.T) {
	if got := F()(); got != 7 {
		t.Fatal("got", got, "want", 7)
	}
}
