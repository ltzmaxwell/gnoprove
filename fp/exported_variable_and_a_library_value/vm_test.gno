package exportedvariableandalibraryvalue

import (
	"testing"

	"gno.land/p/demo/num"
)

func TestVM(cur realm, t *testing.T) {
	if got := F(cross(cur), num.W{&X}); got != 5 {
		t.Errorf("F = %d, want 5", got)
	}
}
