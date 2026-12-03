package k96

import "testing"

func TestBadReadsOriginalMap(t *testing.T) {
	if got := Bad(&S{M: map[string]int{"a": 1}}); got != 1 {
		t.Fatal("Bad returned", got, "want 1; the range snapshots the map")
	}
}
