package saan156

import "testing"

func TestShiftAgainstANumber(t *testing.T) {
	if got := Same(64); got != false {
		t.Fatal("got", got, "want", false)
	}
}
