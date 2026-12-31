package octalindexinalist

import "testing"

func TestVM(cur realm, t *testing.T) {
	if got := F(); got != 9 {
		t.Errorf("got %v, want 9", got)
	}
	if got := G(); got != 0 {
		t.Errorf("got %v, want 0", got)
	}
}
