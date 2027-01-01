package typeruletakenbyastartvalue

import "testing"

func TestVM(t *testing.T) {
	if got := v; got != 3 {
		t.Errorf("got %v, want 3", got)
	}
}
