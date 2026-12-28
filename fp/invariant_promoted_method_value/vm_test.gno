package invpromo

import "testing"

func TestDoIsNine(t *testing.T) {
	if got := Do(); got != 9 {
		t.Fatal("got", got, "want 9")
	}
}
