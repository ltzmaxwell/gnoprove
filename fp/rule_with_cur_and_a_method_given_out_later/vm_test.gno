package rulewithcurandamethodgivenoutlater

import "testing"

func TestVM(t *testing.T) {
	Give()(-5)
	if got := Total(); got != -5 {
		t.Errorf("Total() = %d, want -5", got)
	}
}
