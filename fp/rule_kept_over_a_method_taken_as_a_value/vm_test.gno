package rulekeptoveramethodtakenasavalue

import "testing"

func TestVM(cur realm, t *testing.T) {
	G(cross(cur))
	if got := F(cross(cur)); got != 1 {
		t.Errorf("F() = %d, want 1", got)
	}
}
