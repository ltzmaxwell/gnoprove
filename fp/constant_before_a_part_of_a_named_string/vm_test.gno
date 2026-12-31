package constantbeforeapartofanamedstring

import "testing"

func TestVM(t *testing.T) {
	if got := F("ab"); got != 0 {
		t.Errorf("got %v, want 0", got)
	}
}
