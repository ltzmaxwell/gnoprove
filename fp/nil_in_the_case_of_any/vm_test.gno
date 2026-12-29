package nilcase

import "testing"

func TestVM(t *testing.T) {
	if got := Kind(); got != 1 {
		t.Errorf("Kind() = %d, want 1", got)
	}
}
