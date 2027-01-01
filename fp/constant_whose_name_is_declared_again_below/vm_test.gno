package constantwhosenameisdeclaredagainbelow

import "testing"

// The gno it was found on answered false.
func TestVM(t *testing.T) {
	if got := F(); got != true {
		t.Errorf("got %v, want true", got)
	}
}
