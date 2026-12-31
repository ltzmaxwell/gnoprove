package halfwaycomparisonaftertheplace

import (
	"testing"

	"gno.land/p/demo/calm"
)

func TestVM(cur realm, t *testing.T) {
	Do(cross(cur), calm.V{F: Set})
	if got := Total(); got != 5 {
		t.Errorf("got %v, want 5", got)
	}
}
