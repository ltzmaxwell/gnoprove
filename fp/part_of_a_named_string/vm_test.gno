package pons191

import "testing"

// The gno it was found on answered 2.
func TestPartOfANamedString(t *testing.T) {
	if got := F1(); got != 1 {
		t.Fatal("got", got, "want", 1)
	}
}
