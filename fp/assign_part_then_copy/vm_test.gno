package ptc

import "testing"

func TestCopiedIsNine(t *testing.T) {
	if got := Copied(); got != 9 {
		t.Fatal("got", got, "want 9")
	}
}
