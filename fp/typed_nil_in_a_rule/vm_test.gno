package typednilinar

import "testing"

func TestX(t *testing.T) {
	if !F() || any(g) == nil {
		t.Fatal()
	}
}
