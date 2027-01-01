package lcat

import "testing"

// The gno it was found on answered false.
func TestLibraryChangesAType(t *testing.T) {
	if got := F(); got != true {
		t.Fatal("got", got, "want", true)
	}
}
