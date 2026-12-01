package p

import "gno.land/p/nt/avl/v0"

var t = avl.NewTree()

// This file sorts first and imports avl, which implies avl/ledger. A sibling
// names avl/pkgmap, and the model is chosen once per package, so ledger must
// not expand first and declare Tree a second time.
// @ requires owns(Tree(t))
// @ ensures  owns(Tree(t)) && t.Get("a") == any("x")
func Put() bool { return t.Set("a", "x") }
