package structreplacedbythenextinalist

import "testing"

func TestVM(t *testing.T) {
	if got := F(); got != 2 {
		t.Errorf("F() = %v, want 2", got)
	}
}
