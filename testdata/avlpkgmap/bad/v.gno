package p

import "gno.land/p/nt/avl/v0"

// @ use "avl/pkgmap"

var t = avl.NewTree()

// A contract that writes the tree is not a specification: a Viper function
// has no state, so Set in a contract is refused.
// @ requires owns(Tree(t))
// @ ensures  owns(Tree(t)) && t.Set("s", "x")
func Wrong(s string) bool { return t.Set("s", s) }
