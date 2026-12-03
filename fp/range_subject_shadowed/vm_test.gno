package c

import "testing"

func TestShadIsThree(t *testing.T) {
	if got := Shad(); got != 3 {
		t.Fatal("Shad returned", got, "want 3")
	}
}
