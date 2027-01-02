package rcvsecond

import "testing"

func TestVM(t *testing.T) {
	if got := (*K)(nil).Mk().Get(); got != -7 {
		t.Errorf("got %v, want -7", got)
	}
}
