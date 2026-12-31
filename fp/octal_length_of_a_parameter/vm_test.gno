package octallengthofaparameter

import "testing"

func TestVM(cur realm, t *testing.T) {
	if got := F([010]int{}); got != 8 {
		t.Errorf("got %v, want 8", got)
	}
	if got := H([010]int{}); got != 8 {
		t.Errorf("got %v, want 8", got)
	}
}
