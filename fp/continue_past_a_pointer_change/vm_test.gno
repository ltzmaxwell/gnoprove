package continuepastapointerchange

import "testing"

func TestVM(t *testing.T) {
	if got := F(true); got != 0 {
		t.Errorf("F(true) = %v, want 0", got)
	}
}
