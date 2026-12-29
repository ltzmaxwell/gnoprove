// PKGPATH: gno.land/r/demo/likeavl
package likeavl

// @ use "avl/map" S
import "gno.land/p/demo/avl"

type S struct{ tr avl.Tree }

var s S

// @ requires owns(MapTree(s.tr))
// @ ensures owns(MapTree(s.tr)) && result
func F() bool {
	s.tr.Set("a", "b")
	return s.tr.Has("a")
}
