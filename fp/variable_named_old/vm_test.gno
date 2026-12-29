package variablenamedold

import "testing"

func TestVM(t *testing.T) {
	if got := F(3) == old(3); got != false {
		t.Errorf("F(3) == old(3) = %v, want false", got)
	}
}
