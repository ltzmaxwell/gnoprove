package invls

import "testing"

func TestInvariantLibrarySorts(t *testing.T) {
	Sort()
	if got := Look(); got != 1 {
		t.Fatal("got", got, "want", 1)
	}
}
