package mapwalkedtwicebyoneloop

import "testing"

func TestVM(cur realm, t *testing.T) {
	if a, b := F(); a != 1 || b != 2 {
		t.Errorf("got %d %d, want 1 2", a, b)
	}
}
