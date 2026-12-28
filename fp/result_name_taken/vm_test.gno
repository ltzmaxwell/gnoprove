package rnt

import "testing"

func TestFIgnoresIt(t *testing.T) {
	if got := F(7); got != 5 {
		t.Fatal("got", got, "want 5")
	}
}
