package wholenumbertofloat32roundsonce

import "testing"

func TestVM(t *testing.T) {
	if got := F(1<<60 + 1<<36 + 1); got != false {
		t.Errorf("got %v, want false", got)
	}
}
