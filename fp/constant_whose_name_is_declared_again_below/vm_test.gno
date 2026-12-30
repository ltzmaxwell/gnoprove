package constantwhosenameisdeclaredagainbelow

import "testing"

func TestVM(t *testing.T) {
	if got := F(); got != false {
		t.Errorf("got %v, want false", got)
	}
}
