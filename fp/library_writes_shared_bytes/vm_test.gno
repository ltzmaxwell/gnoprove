package lwsb

import "testing"

func TestLibraryWritesSharedBytes(t *testing.T) {
	if got := F(); got != 9 {
		t.Fatal("got", got, "want", 9)
	}
}
