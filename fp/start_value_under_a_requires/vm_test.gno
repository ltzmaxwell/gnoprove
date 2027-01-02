package startrequires

import "testing"

func TestVM(t *testing.T) {
	if got := Show(); got != -7 {
		t.Errorf("got %v, want -7", got)
	}
}
