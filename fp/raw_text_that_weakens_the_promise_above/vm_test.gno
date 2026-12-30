package rawtextthatweakensthepromiseabove

import "testing"

func TestVM(cur realm, t *testing.T) {
	if got := F(3); got != 3 {
		t.Errorf("got %v, want 3", got)
	}
}
