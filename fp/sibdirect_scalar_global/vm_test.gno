package sib

import "testing"

func TestDoSiblingWriteSeen(t *testing.T) {
	x = 0
	Do()
	if x != 7 {
		t.Fatal("x =", x, "want 7")
	}
}
