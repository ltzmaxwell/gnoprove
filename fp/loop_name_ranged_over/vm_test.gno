package loopnamerange

import "testing"

func TestVM(t *testing.T) {
	if got := F([]int{4, 7}, 2); got != 0 {
		t.Errorf("got %v, want 0", got)
	}
}
