package niawc

import "testing"

func TestIsFifty(t *testing.T) {
	if got := F(); got != 50 {
		t.Fatal("got", got, "want 50")
	}
}
