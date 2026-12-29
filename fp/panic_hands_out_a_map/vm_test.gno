package thrownmap

import (
	"testing"
)

func TestVM(cur realm, t *testing.T) {
	Do(cross(cur))
	if got := Read(); got != 1 {
		t.Errorf("Read() = %d, want 1", got)
	}
}
