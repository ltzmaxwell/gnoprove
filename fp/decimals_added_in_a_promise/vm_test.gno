package decimalsaddedinapromise

import "testing"

func TestVM(t *testing.T) {
	k := 0.3
	if got := F(0.3) == (k == 0.1+0.2); got != false {
		t.Errorf("F(0.3) == (k == 0.1+0.2) = %v, want false", got)
	}
}
