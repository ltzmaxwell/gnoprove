package paramaliastreetwo

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

type S struct{ T, U *avl.Tree }

// @ requires owns(p.T) && owns(p.U) && owns(Tree(p.T)) && owns(Tree(p.U))
// @ ensures  owns(p.T) && owns(p.U) && owns(Tree(p.T)) && owns(Tree(p.U))
// @ ensures  total(p.U) == old(total(p.U))
func G(p *S) { p.T.Set("x", int64(5)) }
