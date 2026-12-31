package iteany

import "testing"

func TestVM(t *testing.T) {
	if got := F(false, 3) == any(int64(3)); got != false {
		t.Errorf("F(false, 3) == any(int64(3)) = %v, want false", got)
	}
}
