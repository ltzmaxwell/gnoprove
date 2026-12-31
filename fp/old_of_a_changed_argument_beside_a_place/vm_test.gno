package oldofachangedargumentbesideaplace

import "testing"

func TestVM(t *testing.T) {
	if Seven(&Box{}, 3) {
		t.Error("Seven(&Box{}, 3) = true, want false")
	}
	if got := Five(&Box{}); got != 5 {
		t.Errorf("Five(&Box{}) = %d, want 5", got)
	}
}
