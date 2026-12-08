package sortoracle

import (
	"sort"
	"testing"
)

func TestSortOracle(t *testing.T) {
	xs := sort.IntSlice{3, 1, 2}
	// assume func sort.Sort(data sort.Interface)
	//   requires data != nil
	//   ensures  true
	if sort.Sort(xs); xs[0] != 1 || xs[1] != 2 || xs[2] != 3 {
		t.Fatalf("sort.Sort failed: %v", xs)
	}
}
