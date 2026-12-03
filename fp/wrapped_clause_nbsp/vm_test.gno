package r

import "testing"

func TestN1IsOne(t *testing.T) {
	if got := N1(); got != 1 {
		t.Fatal("N1 returned", got, "want 1")
	}
}
