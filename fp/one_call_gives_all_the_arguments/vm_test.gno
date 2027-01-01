package onecallgivesallthearguments

import "testing"

func TestVM(cur realm, t *testing.T) {
	if got := F(); got != 2 {
		t.Errorf("got %v, want 2", got)
	}
}
