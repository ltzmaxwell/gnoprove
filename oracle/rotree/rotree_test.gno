package rotreeoracle

import (
	"testing"

	"gno.land/p/nt/avl/rotree/v0"
	"gno.land/p/nt/avl/v0"
)

func TestRotreeWrapContract(t *testing.T) {
	tr := avl.NewTree()
	// assume func rotree.Wrap(tree *avl.Tree, makeEntrySafeFn func(any) any) *rotree.ReadOnlyTree
	//   ensures result != nil
	if ro := rotree.Wrap(tr, nil); ro == nil {
		t.Fatal("rotree.Wrap returned nil")
	}
}
