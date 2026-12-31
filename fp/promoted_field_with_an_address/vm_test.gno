package heldpromoted

import "testing"

func TestVM(t *testing.T) {
	if got := F(); got != 0 {
		t.Errorf("F() = %v, want 0", got)
	}
}
