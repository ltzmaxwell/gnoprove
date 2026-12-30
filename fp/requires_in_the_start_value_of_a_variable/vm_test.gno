package requiresinthestartvalueofavariable

import "testing"

func TestVM(cur realm, t *testing.T) {
	if got := y; got != -5 {
		t.Errorf("got %v, want -5", got)
	}
}
