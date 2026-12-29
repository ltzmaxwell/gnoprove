package caanb154

import "testing"

func TestComparisonAsANamedBool(t *testing.T) {
	if got := On(false, 3); got != 2 {
		t.Fatal("got", got, "want", 2)
	}
}
