package variablenamedlikeaghost

import "testing"

func TestVM(t *testing.T) {
	if got := F() == limit(); got != false {
		t.Errorf("F() == limit() = %v, want false", got)
	}
}
