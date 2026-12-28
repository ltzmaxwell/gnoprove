package ptat

import "testing"

func TestPointerToAnotherType(t *testing.T) {
	if got := F(); got != false {
		t.Fatal("got", got, "want", false)
	}
}
