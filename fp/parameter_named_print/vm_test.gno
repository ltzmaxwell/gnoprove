package main

import "testing"

func TestParameterNamedPrint(t *testing.T) {
	n := 0
	if got := bug(&n, func(q *int) { *q = 7 }); got != 7 {
		t.Fatalf("got %d, want 7", got)
	}
}
