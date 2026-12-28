package npfhz

import "testing"

func TestTypedNil(t *testing.T) {
	if got := Look(); got != 0 {
		t.Fatal("got", got, "want", 0)
	}
}
