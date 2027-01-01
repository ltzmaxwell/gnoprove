package typeofaloopvariablefromoutside

import "testing"

// The gno it was found on answered 0.
func TestVM(t *testing.T) {
	if got := F([1][2]int{{1, 2}}); got != 1 {
		t.Errorf("got %v, want 1", got)
	}
}
