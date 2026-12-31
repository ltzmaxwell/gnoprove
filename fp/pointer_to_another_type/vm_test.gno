package ptat

import "testing"

// The gno it was found on answered false.
func TestPointerToAnotherType(t *testing.T) {
	if got := F(); got != true {
		t.Fatal("got", got, "want", true)
	}
}
