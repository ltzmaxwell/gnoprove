package ghostresulta

import "testing"

func TestX(t *testing.T) {
	var p *T
	if F(p) == (any(p) == nil) {
		t.Fatal()
	}
}
