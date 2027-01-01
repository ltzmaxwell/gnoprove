package anynilbesideapointer

import "testing"

func TestVM(t *testing.T) {
	if got := F(nil); got != true {
		t.Errorf("got %v, want true", got)
	}
}
