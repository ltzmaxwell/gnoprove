package requiresatreeofaninterfacevalue

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

// @ invariant total >= 0
var total int

type I interface{ Set(x any) }
type A struct{ n int }

// @ requires owns(Tree(x.(*avl.Tree)))
func (a A) Set(x any) {
	if _, ok := x.(*avl.Tree); !ok { total = -5 }
}

// @ ensures result >= 0
func F() int {
	var i I = A{1}
	i.Set(5)
	return total
}
