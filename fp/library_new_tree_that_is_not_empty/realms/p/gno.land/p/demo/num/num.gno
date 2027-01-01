package num

import (
	"gno.land/p/nt/avl/v0"
)

func NewTree() *avl.Tree {
	t := avl.NewTree()
	t.Set("k", 1)
	return t
}
