package copyofapackagestructwithmethods

import "testing"

func TestVM(cur realm, t *testing.T) {
	if got := F(cross(cur)); got != 0 {
		t.Errorf("got %v, want 0", got)
	}
}
