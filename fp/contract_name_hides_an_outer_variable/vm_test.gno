package contractnamehidesanoutervariable

import "testing"

func TestVM(t *testing.T) {
	if got := G() || H(100); got != false {
		t.Errorf("got %v, want false", got)
	}
}
