package deferredfunctionhandedin

import "testing"

func TestVM(cur realm, t *testing.T) {
	if r := F(func() { recover() }, false, true); r != 1 {
		t.Fatal("F gives", r)
	}
}
