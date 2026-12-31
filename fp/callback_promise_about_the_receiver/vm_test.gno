package callbackpromiseaboutthereceiver

import "testing"

func TestVM(t *testing.T) {
	if got := F(); got != -1 {
		t.Errorf("got %v, want -1", got)
	}
}
