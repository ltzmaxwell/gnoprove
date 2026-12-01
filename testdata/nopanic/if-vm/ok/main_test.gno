package main

import "testing"

// pass_div.gno's F: returns inside C (b != 0), panics just outside (b == 0).
func TestInsideReturns(t *testing.T) {
	if got := F(7, 1); got != 7 {
		t.Fatalf("F(7, 1) = %d, want 7", got)
	}
}

func TestOutsidePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatalf("F(7, 0) returned; want a division-by-zero panic")
		}
	}()
	F(7, 0)
}
