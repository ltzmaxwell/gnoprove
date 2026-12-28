package vubdz

import "testing"

func TestSame(t *testing.T) {
	if got := Differ(); got != false {
		t.Fatal("got", got, "want", false)
	}
}
