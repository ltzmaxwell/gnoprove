package typeofaloopvariablefromoutside

import "testing"

func TestVM(t *testing.T) {
	if got := F([1][2]int{{1, 2}}); got != 0 {
		t.Errorf("got %v, want 0", got)
	}
}
