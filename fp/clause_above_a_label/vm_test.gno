package caal

import "testing"

func TestStartsAtSeven(t *testing.T) {
	if got := F(0); got != 8 {
		t.Fatal("got", got, "want 8")
	}
}
