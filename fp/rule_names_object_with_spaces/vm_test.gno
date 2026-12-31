package rulespace

import "testing"

func TestVM(cur realm, t *testing.T) {
	Give().Set(5)
	if got := Read(cross(cur)); got != 5 {
		t.Errorf("Read() = %d, want 5", got)
	}
}
