package halfwaypointerclearedthroughitsaddress

import (
	"testing"

	"gno.land/p/demo/calm"
)

func TestVM(cur realm, t *testing.T) {
	Do(cross(cur), calm.V{F: Set})
	if got := Total(); got != 5 {
		t.Errorf("Total() = %d, want 5", got)
	}
}
