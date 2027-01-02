package lrm

import "testing"

func TestARoundBeginsWithFifty(cur realm, t *testing.T) {
	if got := F(cross(cur)); got != 50 {
		t.Fatal("the largest total at the start of a round is", got, "want 50")
	}
}
