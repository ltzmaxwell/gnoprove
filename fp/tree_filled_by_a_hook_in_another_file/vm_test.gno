package treefilledbyahookinanotherfile

import "testing"

func TestVM(cur realm, t *testing.T) {
	SetHook(cross(cur), func() { Get().Set("a", "x") })
	if got := F(cross(cur), nil); got != 2 {
		t.Errorf("got %v, want 2", got)
	}
}
