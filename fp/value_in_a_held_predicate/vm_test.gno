package viahp168

import "testing"

func TestValueInAHeldPredicate(t *testing.T) {
	if got := R(); got != 5 {
		t.Fatal("got", got, "want", 5)
	}
}
