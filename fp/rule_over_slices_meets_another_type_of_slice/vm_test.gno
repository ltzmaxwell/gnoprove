package ruleoverslicesmeetsanothertypeofslice

import "testing"

func TestVM(t *testing.T) {
	if got := B(3, []string{"a"}); got != 3 {
		t.Errorf("got %v, want 3", got)
	}
}
