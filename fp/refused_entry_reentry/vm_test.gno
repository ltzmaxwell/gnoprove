package refusedentry2

import "testing"

type caller struct{}

func (caller) M() { Bad() }

func TestResetSeesG7(t *testing.T) {
	g = 0
	reset(caller{})
	if g != 7 {
		t.Fatal("g =", g, "want 7")
	}
}
