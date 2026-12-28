package clc

import "testing"

func TestBadIsSeven(t *testing.T) {
	if got := Bad(7); got != 7 {
		t.Fatal("got", got, "want 7")
	}
}
