package lobai167

import "testing"

func TestLibraryObjectBehindAnInterface(t *testing.T) {
	if got := F(); got != 2 {
		t.Fatal("got", got, "want", 2)
	}
}
