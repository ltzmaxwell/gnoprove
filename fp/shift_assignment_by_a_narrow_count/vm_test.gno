package shiftassignmentbyanarrowcount

import "testing"

// The gno it was found on answered 0 2 and 0 4.
func TestVM(t *testing.T) {
	if a, b := L(257); a != 2 || b != 2 {
		t.Errorf("L(257) = %d %d, want 2 2", a, b)
	}
	if a, b := R(257); a != 4 || b != 4 {
		t.Errorf("R(257) = %d %d, want 4 4", a, b)
	}
}
