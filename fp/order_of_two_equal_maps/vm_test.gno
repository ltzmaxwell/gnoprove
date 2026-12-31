package orderoftwoequalmaps

import "testing"

func TestVM(t *testing.T) {
	if a, b := F(); a != 1 || b != 2 {
		t.Errorf("F() = %d %d, want 1 2", a, b)
	}
}
