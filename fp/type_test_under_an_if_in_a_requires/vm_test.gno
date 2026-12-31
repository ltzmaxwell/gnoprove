package typetestunderanifinarequires

import "testing"

func TestVM(t *testing.T) {
	if Holds(true, T{1}, nil) {
		t.Error("Holds(true, T{1}, nil) = true, want false")
	}
}
