package fno

import "testing"

func TestDiffers(t *testing.T) {
	if F(1) == old(1) {
		t.Fatal("got equal, want different")
	}
}
