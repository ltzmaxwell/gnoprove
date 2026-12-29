package namednot

import "testing"

func TestVM(t *testing.T) {
	f := Flag(true)
	if got := F(f) == !f; got != false {
		t.Errorf("F(f) == !f = %v, want false", got)
	}
}
