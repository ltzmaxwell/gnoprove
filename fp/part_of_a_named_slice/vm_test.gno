package ponl191

import "testing"

func TestPartOfANamedSlice(t *testing.T) {
	if got := F1(); got != false {
		t.Fatal("got", got, "want", false)
	}
}
