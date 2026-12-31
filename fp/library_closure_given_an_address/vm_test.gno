package libraryclosuregivenanaddress

import "testing"

type V struct{}

func (V) Run() { Put(&X) }

func TestVM(t *testing.T) {
	if got := F(V{}); got != 5 {
		t.Errorf("F = %d, want 5", got)
	}
}
