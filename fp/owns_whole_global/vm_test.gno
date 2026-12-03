package w4

import "testing"

func TestA1IsOne(t *testing.T) {
	if got := A1(); got != 1 {
		t.Fatal("A1 returned", got, "want 1")
	}
}
