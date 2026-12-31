package rawrequiresoninit

import "testing"

func TestVM(t *testing.T) {
	if got := F(); got != -2 {
		t.Errorf("F() = %d, want -2", got)
	}
}
