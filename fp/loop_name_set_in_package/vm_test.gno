package loopnamepkg

import "testing"

func TestVM(t *testing.T) {
	Count()
	if got := Total(); got != 2 {
		t.Errorf("got %v, want 2", got)
	}
}
