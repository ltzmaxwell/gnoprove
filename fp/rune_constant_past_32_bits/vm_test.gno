package runeconst

import "testing"

func TestVM(t *testing.T) {
	if got := F(); got != -131071 {
		t.Errorf("F() = %d, want -131071", got)
	}
}
