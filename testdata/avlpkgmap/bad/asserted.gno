package p

import "gno.land/p/nt/avl/v0"

// @ use "avl/pkgmap"

var t = avl.NewTree()

// The Set stores an int, the Get then asserts a string. The assertion must be
// checked, not assumed, so this contract cannot prove.
// @ requires owns(Tree(t))
// @ ensures  false
func Bad() string {
	t.Set("k", 1)
	if v := t.Get("k"); v != nil {
		return v.(string)
	}
	return ""
}
