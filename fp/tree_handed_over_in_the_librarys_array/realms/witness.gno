// PKGPATH: gno.land/r/demo/treehandedoverinthelibrarysarray
package treehandedoverinthelibrarysarray

import (
	"gno.land/p/demo/num"
	"gno.land/p/nt/bptree/v0"
)

// @ use "bptree/map"

// @ ensures result == false
func F(cur realm) bool {
	t := bptree.NewBPTree32()
	k := num.A{t}.Keeper()
	k.Put("a")
	return t.Has("a") && t.Get("a") == nil
}
