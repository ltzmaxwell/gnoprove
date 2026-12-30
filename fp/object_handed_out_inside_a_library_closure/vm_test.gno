package objecthandedoutinsidealibraryclosure

import "testing"

func TestVM(cur realm, t *testing.T) {
	X()()
	if got := F(cross(cur)); got != 5 {
		t.Errorf("got %v, want 5", got)
	}
}
