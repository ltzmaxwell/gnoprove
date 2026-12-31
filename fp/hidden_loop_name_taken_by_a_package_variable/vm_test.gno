package hiddenloopnametakenbyapackagevariable

import "testing"

func TestVM(t *testing.T) {
	Set(0)
	if got := Get(); got != 1 {
		t.Errorf("got %v, want 1", got)
	}
}
