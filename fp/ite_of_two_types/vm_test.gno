package iteoftwotypes

import "testing"

func TestVM(t *testing.T) {
	if got := F(false, true) == any(B(true)); got != false {
		t.Errorf("F(false, true) == any(B(true)) = %v, want false", got)
	}
}
