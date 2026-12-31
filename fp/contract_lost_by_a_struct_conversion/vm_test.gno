package contractlostbyastructconversion

import (
	"testing"
)

func TestVM(cur realm, t *testing.T) {
	if got := F(cross(cur)); got != -5 {
		t.Errorf("F() = %d, want -5", got)
	}
}
