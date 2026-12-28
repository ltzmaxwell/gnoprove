package wgclz

import "testing"

func TestRem(t *testing.T) {
	if got := F(-1); got != 2 {
		t.Fatal("got", got, "want", 2)
	}
}
