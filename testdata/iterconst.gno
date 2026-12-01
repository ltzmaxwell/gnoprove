package iterconst

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

// A global tree the package never reassigns is a bodiless function: the
// callback lifted from the walk names it as one, with no permission on it,
// and a contract naming the tree names the same function.
var items = avl.NewTree()

// @ requires acc(Tree(items))
// @ ensures  acc(Tree(items)) && bal(items, k) == 1
func Add(k string) {
	items.Set(k, int64(1))
}

// @ requires acc(Tree(items), 1/2)
// @ ensures  acc(Tree(items), 1/2) && res >= 0
func Count() (res int) {
	res = 0
	items.Iterate("", "", func(k string, v any) bool {
		return false
	})
	return res
}
