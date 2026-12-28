package iruz

import "testing"

func TestStart(t *testing.T) {
	if got := Look(); got != 0 {
		t.Fatal("got", got, "want", 0)
	}
}
