// PKGPATH: gno.land/r/t287a/avlrun
package avlrun

import "gno.land/p/nt/avl/v0"

func F(t *avl.Tree, k string, v any) { t.Set(k, v) }

func main() {
	t := avl.NewTree()
	F(t, "a", nil)
}
