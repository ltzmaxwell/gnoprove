package promotedanyc

import "testing"

func TestX(t *testing.T) {
	var p *T
	if F(p).V == any(p) {
		t.Fatal()
	}
}
