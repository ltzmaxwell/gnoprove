package requiresintheargumentofapanic

import "testing"

func TestVM(cur realm, t *testing.T) {
	func() {
		defer func() { recover() }()
		F(true)
	}()
	if got := Total(); got != -5 {
		t.Errorf("got %v, want -5", got)
	}
}
