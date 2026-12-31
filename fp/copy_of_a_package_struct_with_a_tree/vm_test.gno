package copyofapackagestructwithatree

import "testing"

func TestVM(cur realm, t *testing.T) {
	if got := F(cross(cur)); got != false {
		t.Errorf("got %v, want false", got)
	}
}
