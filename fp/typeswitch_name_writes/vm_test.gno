package tnwz

import "testing"

func TestSwitchWrites(t *testing.T) {
	if got := Look(); got != true {
		t.Fatal("got", got, "want", true)
	}
}
