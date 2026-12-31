package rulekeptunderanameusedtwice

import "testing"

func TestVM(cur realm, t *testing.T) {
	NameClash(cross(cur))
	if got := F(cross(cur)); got != 5 {
		t.Errorf("got %v, want 5", got)
	}
}
