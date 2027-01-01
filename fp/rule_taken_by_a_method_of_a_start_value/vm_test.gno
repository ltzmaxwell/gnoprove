package ruletakenbyamethodofastartvalue

import "testing"

func TestVM(t *testing.T) {
	if got := v; got != 0 {
		t.Errorf("got %v, want 0", got)
	}
}
