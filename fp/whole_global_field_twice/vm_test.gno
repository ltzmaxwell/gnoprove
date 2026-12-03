package w5

import "testing"

func TestGX2IsOne(t *testing.T) {
	if got := GX2(); got != 1 {
		t.Fatal("GX2 returned", got, "want 1")
	}
}
