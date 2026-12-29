package runeconst

import "testing"

func TestVM(t *testing.T) {
	if got := F() == C; got != false {
		t.Errorf("F() == C = %v, want false", got)
	}
}
