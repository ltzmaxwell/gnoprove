package ncnt

import "testing"

func TestF(t *testing.T) {
	if got := F(); got != 2 {
		t.Fatal(got)
	}
}
