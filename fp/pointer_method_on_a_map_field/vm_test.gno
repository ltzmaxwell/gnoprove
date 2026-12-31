package mapfield

import "testing"

func TestF(t *testing.T) {
	if got := T(); got != false {
		t.Fatal("got", got, "want false")
	}
}
