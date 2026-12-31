package oldofachangedpointer

import "testing"

func TestVM(t *testing.T) {
	if Swap(&Box{1}, &Box{2}) {
		t.Error("Swap = true, want false")
	}
}
