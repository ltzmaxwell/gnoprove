package isa

import "testing"

func TestNotSame(t *testing.T) {
	if got := Same(); got != false {
		t.Fatal("got", got, "want false")
	}
}
