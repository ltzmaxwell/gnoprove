package aiapf140

import "testing"

func TestAssertInAPureFunction(t *testing.T) {
	if got := P(7); got != 7 {
		t.Fatal("got", got, "want", 7)
	}
}
