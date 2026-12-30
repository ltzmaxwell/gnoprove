package objecthandedoutbyakeptholder

import "testing"

func TestVM(cur realm, t *testing.T) {
	Open(X()).Set()
	if got := F(cross(cur)); got != 5 {
		t.Errorf("F() = %d, want 5", got)
	}
}
