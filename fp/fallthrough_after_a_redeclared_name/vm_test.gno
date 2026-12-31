package fallthroughafteraredeclaredname

import "testing"

func TestVM(t *testing.T) {
	if got := F(); got != 55 {
		t.Errorf("got %v, want 55", got)
	}
}
