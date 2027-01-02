package ris

import "testing"

func TestFGivesItsArgument(t *testing.T) {
	if got := F(1); got != 1 {
		t.Fatal("F(1) returned", got, "want 1")
	}
}
