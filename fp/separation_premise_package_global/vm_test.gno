package w2

import "testing"

func TestGFIsTwo(t *testing.T) {
	n := 0
	G.P = &n
	G.Q = &n
	if got := GF(); got != 2 {
		t.Fatal("GF returned", got, "want 2")
	}
}
