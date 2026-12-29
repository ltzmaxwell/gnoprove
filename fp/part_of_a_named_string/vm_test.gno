package pons191

import "testing"

func TestPartOfANamedString(t *testing.T) {
	if got := F1(); got != 2 {
		t.Fatal("got", got, "want", 2)
	}
}
