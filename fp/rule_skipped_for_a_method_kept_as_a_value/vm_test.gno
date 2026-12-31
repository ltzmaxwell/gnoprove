package ruleskippedforamethodkeptasavalue

import "testing"

func TestVM(cur realm, t *testing.T) {
	Get()()
	if got := box.n; got != 5 {
		t.Errorf("got %v, want 5", got)
	}
}
