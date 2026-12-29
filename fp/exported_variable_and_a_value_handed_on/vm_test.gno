package exportedvariableandavaluehandedon

import (
	"testing"

	"gno.land/p/demo/num"
)

type V struct{}

func (V) Run() { B.Do(num.W{&X}) }

func TestVM(t *testing.T) {
	if got := F(V{}); got != 5 {
		t.Errorf("F = %d, want 5", got)
	}
}
