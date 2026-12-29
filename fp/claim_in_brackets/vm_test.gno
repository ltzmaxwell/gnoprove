package clib182

import "testing"

func TestClaimInBrackets(t *testing.T) {
	got := R()
	if got != 5 {
		t.Fatal("got", got, "want", 5)
	}
}
