package typednilinal

import "testing"

func TestX(t *testing.T) {
	var p *T
	if F(p) == (W{p}.V == nil) {
		t.Fatal()
	}
}
