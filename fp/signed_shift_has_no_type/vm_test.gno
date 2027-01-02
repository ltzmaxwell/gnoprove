package ssnt

import "testing"

func TestF(t *testing.T) {
	if got := Loop(); got != 2 {
		t.Fatal(got)
	}
}
