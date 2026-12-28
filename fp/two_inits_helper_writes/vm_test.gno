package tihwz

import "testing"

func TestStart(t *testing.T) {
	if got := Look(); got != 5 {
		t.Fatal("got", got, "want", 5)
	}
}
