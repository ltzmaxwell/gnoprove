package decimalbesideafloat32field

import "testing"

func TestVM(t *testing.T) {
	if got := F(T{0.1}) == 0.1; got != false {
		t.Errorf("F(T{0.1}) == 0.1 = %v, want false", got)
	}
}
