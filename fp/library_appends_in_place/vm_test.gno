package laip

import "testing"

func TestLibraryAppendsInPlace(t *testing.T) {
	if got := F(); got != "z" {
		t.Fatal("got", got, "want", "z")
	}
}
