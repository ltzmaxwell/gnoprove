package lciar157

import "testing"

func TestLocalConstantInARule(t *testing.T) {
	if got := F(1); got != 3 {
		t.Fatal("got", got, "want", 3)
	}
}
