package wit

import "testing"

func TestWalksTheFirstMap(t *testing.T) {
	if got := F(); got != 9 {
		t.Fatal("F returned", got, "want 9; the VM keeps walking the first map")
	}
}
