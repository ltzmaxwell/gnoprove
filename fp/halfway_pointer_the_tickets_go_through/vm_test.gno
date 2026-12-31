package halfwaypointertheticketsgothrough

import (
	"testing"

	"gno.land/p/demo/calm"
)

func TestVM(cur realm, t *testing.T) {
	Do(cross(cur), calm.V{F: Set})
	if got := Ok(); got != false {
		t.Errorf("got %v, want false", got)
	}
}
