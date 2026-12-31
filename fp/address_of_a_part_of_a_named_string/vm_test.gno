package addressofapartofanamedstring

import "testing"

func TestVM(t *testing.T) {
	if got := F("abc"); got != 0 {
		t.Errorf("got %v, want 0", got)
	}
}
