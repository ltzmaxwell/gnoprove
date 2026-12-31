package decimalbesideafloat32

import "testing"

func TestVM(t *testing.T) {
	if got := F(0.1) == (float32(0.1) == 0.1); got != false {
		t.Errorf("F(0.1) == (float32(0.1) == 0.1) = %v, want false", got)
	}
}
