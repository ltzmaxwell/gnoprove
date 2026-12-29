package thrownbox

import (
	"testing"

	"gno.land/p/demo/calm"
)

func TestVM(cur realm, t *testing.T) {
	Do(cross(cur), calm.V{F: Give})
	if got := Read(); got != 5 {
		t.Errorf("Read() = %d, want 5", got)
	}
}
