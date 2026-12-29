package variablereadbeforeacall

import "testing"

type V struct{}

func (V) Run() { B.Put(&X) }

func TestVM(t *testing.T) {
	if got := F(V{}); got != 6 {
		t.Errorf("F = %d, want 6", got)
	}
}
