package rulekeptoveralibraryinnercell

import "testing"

func TestVM(cur realm, t *testing.T) {
	LibInner(cross(cur))
	if got := F(cross(cur)); got != 5 {
		t.Errorf("got %v, want 5", got)
	}
}
