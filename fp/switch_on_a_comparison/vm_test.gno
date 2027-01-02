package swcmp

import "testing"

func TestF(t *testing.T) {
	if got := F(3); got != 2 {
		t.Fatal(got)
	}
}
