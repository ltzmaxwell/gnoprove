package caanb154

import "testing"

// The gno it was found on answered 2.
func TestComparisonAsANamedBool(t *testing.T) {
	if got := On(false, 3); got != 1 {
		t.Fatal("got", got, "want", 1)
	}
}
