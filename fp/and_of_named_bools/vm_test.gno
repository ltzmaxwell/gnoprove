package namedand

import "testing"

func TestVM(t *testing.T) {
	f, g := Flag(true), Flag(true)
	if got := F(f, g) == (f && g); got != false {
		t.Errorf("F(f, g) == (f && g) = %v, want false", got)
	}
}
