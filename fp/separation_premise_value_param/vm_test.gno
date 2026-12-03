package a

import "testing"

func TestParenIsTwo(t *testing.T) {
	n := 0
	if got := Paren(PQ{P: &n, Q: &n}); got != 2 {
		t.Fatal("Paren returned", got, "want 2")
	}
}
