package iawz

import "testing"

func TestSortWrites(t *testing.T) {
	Bad()
	if got := Look(); got != 2 {
		t.Fatal("got", got, "want 2")
	}
}
