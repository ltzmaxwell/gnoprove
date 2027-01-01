package ponl191

import "testing"

// The gno it was found on answered false.
func TestPartOfANamedSlice(t *testing.T) {
	if got := F1(); got != true {
		t.Fatal("got", got, "want", true)
	}
}
