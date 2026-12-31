package num

import (
	"gno.land/p/nt/avl/v0"
)

func Do(f func() *avl.Tree) { f().Set("a", "x") }
