package coinsinananyfieldofalibrary

import "testing"

func TestVM(cur realm, t *testing.T) {
	if a, b := B(cross(cur)); a != 5 || b != 7 {
		t.Errorf("got %v %v, want 5 7", a, b)
	}
}
