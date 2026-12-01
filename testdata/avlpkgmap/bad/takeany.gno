package p

import "gno.land/p/nt/avl/v0"

// @ use "avl/pkgmap"

var t = avl.NewTree()

// A type assertion on an arbitrary interface is the caller's obligation, not
// something the value-map model may assume.
// @ ensures result == x.(string)
func TakeAny(x any) string { return x.(string) }
