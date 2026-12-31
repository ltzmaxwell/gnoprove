package quantifierinsideold

import "testing"

func TestVM(t *testing.T) {
	if got := F(3) || G(3) || H(3); got != false {
		t.Errorf("got %v, want false", got)
	}
}
