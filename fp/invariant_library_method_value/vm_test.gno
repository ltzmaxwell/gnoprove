package ilmv

import "testing"

func TestInvariantLibraryMethodValue(t *testing.T) {
	Go()
	if got := Look(); got != 1 {
		t.Fatal("got", got, "want", 1)
	}
}
