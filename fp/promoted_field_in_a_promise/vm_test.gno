package heldclause

import "testing"

func TestVM(t *testing.T) {
	a := &A{&B{}}
	if got := F(a) == (a.p != nil); got != false {
		t.Errorf("F(a) == (a.p != nil) = %v, want false", got)
	}
}
