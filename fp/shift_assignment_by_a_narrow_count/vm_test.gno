package shiftassignmentbyanarrowcount

import "testing"

func TestVM(t *testing.T) {
	if a, b := L(257); a != 0 || b != 2 {
		t.Errorf("L(257) = %d %d, want 0 2", a, b)
	}
	if a, b := R(257); a != 0 || b != 4 {
		t.Errorf("R(257) = %d %d, want 0 4", a, b)
	}
}
