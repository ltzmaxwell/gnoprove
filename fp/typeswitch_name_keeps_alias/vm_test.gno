package typeswitch_name_keeps_alias

import "testing"

func TestVM(t *testing.T) {
	g.N = 1
	if r := h(&T{N: 7}); r == g.N || r != 7 {
		t.Errorf("h gave %v with g.N = %v, want 7 and 1", r, g.N)
	}
}
