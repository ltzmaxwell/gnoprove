package exportedvariableandamethodresult

import "testing"

type V struct{}

func (V) Run() { B.Do(V{}) }

func TestVM(t *testing.T) {
	if got := F(V{}); got != 5 {
		t.Errorf("F = %d, want 5", got)
	}
}

func (V) Ptr() *int { return &X }
