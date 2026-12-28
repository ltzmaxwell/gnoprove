package swa

import "testing"

func TestHasAfterPut(t *testing.T) {
	Put()
	if !Has() {
		t.Fatal("got false, want true")
	}
}
