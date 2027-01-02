package roas

import "testing"

func TestAddGivesItsFirst(t *testing.T) {
	if got := Add(1, 2); got != 1 {
		t.Fatal("Add(1, 2) returned", got, "want 1")
	}
}
