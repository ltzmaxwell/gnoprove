package ruleoverstringsmeetsalistofnumbers

import "testing"

func TestVM(t *testing.T) {
	if got := B(3); got != 3 {
		t.Errorf("got %v, want 3", got)
	}
}
