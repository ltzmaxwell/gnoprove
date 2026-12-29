package heldinplace

import "testing"

func TestVM(t *testing.T) {
	if got := New().in.p != nil; got != false {
		t.Errorf("New().in.p != nil = %v, want false", got)
	}
}
