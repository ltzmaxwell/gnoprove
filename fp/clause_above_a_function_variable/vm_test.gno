package caafv

import "testing"

func TestIsSeven(t *testing.T) {
	if got := G(); got != 7 {
		t.Fatal("got", got, "want 7")
	}
}
