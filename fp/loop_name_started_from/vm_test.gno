package loopnamestart

import "testing"

func TestVM(t *testing.T) {
	if got := F(); got != 0 {
		t.Errorf("got %v, want 0", got)
	}
}
