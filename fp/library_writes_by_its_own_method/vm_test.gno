package slib185

import (
	"testing"

	"gno.land/p/demo/calm"
)

func TestLibraryWritesByItsOwnMethod(cur realm, t *testing.T) {
	for i, f := range []func(){Sorted, Converted} {
		xs = []int{3, 1}
		Do(cross(cur), calm.V{F: f})
		if got := Total(); got != 1 {
			t.Fatal("case", i, "got", got, "want", 1)
		}
	}
}
