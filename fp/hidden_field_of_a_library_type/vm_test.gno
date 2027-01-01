package hfolt

import "testing"

func TestF(t *testing.T) {
	if n := F().Len(); n != 2 {
		t.Fatal("length", n)
	}
}
