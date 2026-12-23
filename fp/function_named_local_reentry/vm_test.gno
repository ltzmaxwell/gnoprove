package main

import "testing"

func TestFunctionNamedLocalReentry(t *testing.T) {
	if got := Bug(func(int) { kept["a"] = 7 }); got != 7 {
		t.Fatalf("got %d, want 7", got)
	}
}
