package exportedcoinsreadbyahelper

import (
	"testing"

	"gno.land/p/demo/num"
)

func TestVM(cur realm, t *testing.T) {
	if got := F(cross(cur), num.W{&Fee[0].Amount}); got != 2 {
		t.Errorf("F = %d, want 2", got)
	}
}
