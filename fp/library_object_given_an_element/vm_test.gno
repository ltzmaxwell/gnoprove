package libraryobjectgivenanelement

import "testing"

type V struct{}

func (V) Run() { B.Put(&O[0].N) }

func TestVM(t *testing.T) {
	if got := F(V{}); got != 5 {
		t.Errorf("F = %d, want 5", got)
	}
}
