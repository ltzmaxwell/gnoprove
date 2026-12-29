package loopsteprunsacallbacktwice

import "testing"

func TestVM(t *testing.T) {
	if got := F(); got != 1 {
		t.Errorf("F() = %v, want 1", got)
	}
}
