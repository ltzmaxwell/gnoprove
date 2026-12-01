package sugarshadow

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

// The package declares balance, so the readable word would mean it:
// balance(t, a) is refused by name rather than read as bal(t, a).
func balance() int64 { return 0 }

// @ requires owns(Tree(t))
// @ ensures  owns(Tree(t)) && balance(t, a) >= 0
func sugarShadow(t *avl.Tree, a string) {}
