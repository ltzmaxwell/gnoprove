package assertinthemiddleofastatement

import "testing"

func TestVM(t *testing.T) {
	a, k, there := A{n: 1}, 1, 0
	at := func() A {
		there = k
		return a
	}
	_ = at().
		F(&k).
		n
	if there != 1 || k != 2 {
		t.Errorf("k is %d there and %d after, want 1 and 2", there, k)
	}
}
