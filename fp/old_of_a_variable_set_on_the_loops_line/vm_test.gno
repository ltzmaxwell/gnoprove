package oldofavariablesetontheloopsline

import "testing"

func TestVM(t *testing.T) {
	if got := F(&Box{}, 3); got != false {
		t.Errorf("got %v, want false", got)
	}
}
