package comparisonjoinedwithanamedbool

import "testing"

func TestVM(t *testing.T) {
	if got := F(5, true); got != 0 {
		t.Errorf("got %v, want 0", got)
	}
}
