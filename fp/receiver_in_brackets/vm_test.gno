package rcvbrackets

import "testing"

func TestVM(t *testing.T) {
	if got := Show(); got != 0 {
		t.Errorf("got %v, want 0", got)
	}
}
