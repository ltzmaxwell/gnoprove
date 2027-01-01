package constanthandsoveritsmethods

import (
	"testing"

	"gno.land/p/demo/num"
)

func TestVM(cur realm, t *testing.T) {
	if got := F(cross(cur), num.Quiet); got != 1 {
		t.Errorf("got %v, want 1", got)
	}
}
