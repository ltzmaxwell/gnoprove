package looprulekey

import "testing"

func TestVM(t *testing.T) {
	if got := F([]int{1, 2, 3}); got != 3 {
		t.Errorf("got %v, want 3", got)
	}
}
