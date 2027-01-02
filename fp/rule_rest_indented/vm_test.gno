package rri

import "testing"

func TestTotalIsFifty(cur realm, t *testing.T) {
	Add(cross(cur), 50)
	if got := Total(); got != 50 {
		t.Fatal("Total returned", got, "want 50")
	}
}
