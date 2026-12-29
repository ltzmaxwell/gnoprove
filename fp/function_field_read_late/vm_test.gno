package functionfiel

import "testing"

func TestVM(t *testing.T) {
	if got := T1(); got != true {
		t.Errorf("got %v, want true", got)
	}
}
