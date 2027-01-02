package looprulevalue

import "testing"

func TestVM(t *testing.T) {
	if got := F([]int{1, 2, 3}); got != 2 {
		t.Errorf("got %v, want 2", got)
	}
}
