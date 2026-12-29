package decimalsmultipliedinapromise

import "testing"

func TestVM(t *testing.T) {
	k := 0.3
	if got := F(0.3) == (k < 3*0.1); got != false {
		t.Errorf("F(0.3) == (k < 3*0.1) = %v, want false", got)
	}
}
