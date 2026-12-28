package blbb184

import "testing"

func TestBlankBeforeABracket(t *testing.T) {
	got := R()
	if got != 5 {
		t.Fatal("got", got, "want", 5)
	}
}
