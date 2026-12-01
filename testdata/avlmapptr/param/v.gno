package p

import "gno.land/p/nt/avl/v0"

// @ use "avl/map" S
type S struct{ a *avl.Tree }

func take(t *avl.Tree) {
	_ = t
}
