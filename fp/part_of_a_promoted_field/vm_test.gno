package promoted

import "testing"

func TestVM(t *testing.T) {
	if got := First(); got != 7 {
		t.Errorf("First() = %d, want 7", got)
	}
}
