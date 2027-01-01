package codefencelongerthanthecap

import "testing"

func TestVM(t *testing.T) {
	if got := F(); got != 1024 {
		t.Errorf("got %v, want 1024", got)
	}
}
