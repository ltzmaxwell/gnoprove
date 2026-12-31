package rulekeptoveraboxourliteralputsinalentcell

import (
	"testing"
)

func TestVM(cur realm, t *testing.T) {
	G(cross(cur))
	if got := F(cross(cur)); got != 5 {
		t.Errorf("F() = %d, want 5", got)
	}
}
