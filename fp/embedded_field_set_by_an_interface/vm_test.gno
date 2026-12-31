package embeddedfieldsetbyaninterface

import "testing"

func TestVM(t *testing.T) {
	if got := F(); got != 5 {
		t.Errorf("F() = %v, want 5", got)
	}
}
