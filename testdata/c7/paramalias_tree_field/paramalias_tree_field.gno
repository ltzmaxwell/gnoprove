package paramaliastreefield

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

type S struct{ T *avl.Tree }

// @ requires owns(Tree(a.T)) && owns(Tree(b.T))
// @ ensures  owns(Tree(a.T)) && owns(Tree(b.T))
// @ ensures  total(b.T) == old(total(b.T))
func F(a, b S) {
	a.T.Set("x", int64(5))
}
