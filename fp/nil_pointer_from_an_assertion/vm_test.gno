package nilpointerfromanassertion

import "testing"

func TestVM(t *testing.T) {
	if got := F(); got != false {
		t.Errorf("F() = %v, want false", got)
	}
}
