package receivercall

import "testing"

func TestVM(t *testing.T) {
	if got := T1(); got != 1 {
		t.Errorf("got %v, want 1", got)
	}
}
