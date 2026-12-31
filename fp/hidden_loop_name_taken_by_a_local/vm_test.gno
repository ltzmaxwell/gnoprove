package hiddenloopnametakenbyalocal

import "testing"

func TestVM(t *testing.T) {
	if got := G(3); got != false {
		t.Errorf("got %v, want false", got)
	}
}
