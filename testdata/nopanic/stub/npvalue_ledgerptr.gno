package vled

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"
type S struct{ t *avl.Tree }

// A *avl.Tree field holding Tree may still be nil: the condition fails.
// @ requires owns(s.t) && owns(Tree(s.t))
// @ ensures  owns(s.t) && owns(Tree(s.t))
// @ nopanic
func Has(s *S) bool { return s.t.Has("k") }
