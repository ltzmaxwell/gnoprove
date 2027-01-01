package constantgivesalibraryafunction

import "testing"

func TestVM(cur realm, t *testing.T) {
	SetCb(cross(cur), func() { Get().Set("a", "x") })
	if got := F(cross(cur), 1); got != 2 {
		t.Errorf("got %v, want 2", got)
	}
}
