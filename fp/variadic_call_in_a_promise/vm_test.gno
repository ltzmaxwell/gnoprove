package gathered

import "testing"

func TestVM(t *testing.T) {
	a := make([]any, 3)
	if got := F(a) == Cnt(a); got != false {
		t.Errorf("F(a) == Cnt(a) = %v, want false", got)
	}
}
