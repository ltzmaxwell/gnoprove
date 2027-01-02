package rap

import "testing"

func TestFIsOne(t *testing.T) {
	if got := F(); got != 1 {
		t.Fatal("F returned", got, "want 1")
	}
}
