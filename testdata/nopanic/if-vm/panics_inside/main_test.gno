package main

import "testing"

// fail_inside_C.gno's F (copied as fail_inside_c.gno): n = 101 is inside
// C (n >= 0) and panics, the VM side of the prover's '// nopanic: panic'.
func TestInsideCPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatalf("F(101) returned; want a panic")
		}
	}()
	F(101)
}
