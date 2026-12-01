package vemb

import "gno.land/p/nt/avl/v0"

// An embedded *avl.Tree is a pointer receiver even on a value: may be nil.
type E struct{ *avl.Tree }

var e E

// @ nopanic
func G() bool { return e.Has("k") }
