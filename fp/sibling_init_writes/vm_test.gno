package siw

import "testing"

func TestLookIsOne(t *testing.T) {
	if got := Look(); got != 1 {
		t.Fatal("got", got, "want 1")
	}
}
