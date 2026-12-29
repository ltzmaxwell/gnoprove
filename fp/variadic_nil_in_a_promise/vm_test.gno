package gatherednil

import "testing"

func TestVM(t *testing.T) {
	var p *T
	if got := F(p) == None(p); got != false {
		t.Errorf("F(p) == None(p) = %v, want false", got)
	}
}
