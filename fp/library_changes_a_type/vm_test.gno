package lcat

import "testing"

func TestLibraryChangesAType(t *testing.T) {
	if got := F(); got != false {
		t.Fatal("got", got, "want", false)
	}
}
