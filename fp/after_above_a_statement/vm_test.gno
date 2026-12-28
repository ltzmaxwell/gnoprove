package aaas

import "testing"

func TestIsSeven(t *testing.T) {
	if got := F(0); got != 7 {
		t.Fatal("got", got, "want 7")
	}
}
