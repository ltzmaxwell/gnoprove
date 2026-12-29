package setbylib

import "testing"

type V struct{}

func (V) Run() { X.Set() }

func TestVM(t *testing.T) {
	if got := F(V{}); got != 5 {
		t.Errorf("F = %d, want 5", got)
	}
}
