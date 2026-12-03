package demo

import "testing"

func TestK4IsOne(t *testing.T) {
	if got := K4(); got != 1 {
		t.Fatal("K4 returned", got, "want 1")
	}
}
