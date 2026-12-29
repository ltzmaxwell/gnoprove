// PKGPATH: gno.land/r/demo/likeavl
package likeavl

// @ use "avl/objects" T
import "gno.land/p/demo/avl"

type T struct{ N int }

var objs avl.Tree

// @ invariant forall k string :: {obj(objs, k)} has(objs, k) ==> obj(objs, k).N >= 0

// @ ensures result == 0
func F() int {
	x := &T{1}
	objs.Set("a", x)
	if objs.Has("a") {
		return 0
	}
	return 1
}
