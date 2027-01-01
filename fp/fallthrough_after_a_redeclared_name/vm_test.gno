package fallthroughafteraredeclaredname

import "testing"

// The gno it was found on answered 55.
func TestVM(t *testing.T) {
	if got := F(); got != 51 {
		t.Errorf("got %v, want 51", got)
	}
}
