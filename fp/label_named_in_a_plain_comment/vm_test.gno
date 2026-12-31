package labelnamedinaplaincomment

import "testing"

func TestVM(t *testing.T) {
	if got := F1(&Box{}, 3) || F2(&Box{}, 3) || F3(&Box{}, 3) || F4(&Box{}, 3); got != false {
		t.Errorf("got %v, want false", got)
	}
}
