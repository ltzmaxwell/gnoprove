package num

import (
	"gno.land/p/nt/avl/v0"
)

type K struct{ X any }

func (k *K) Go() { k.X.(*avl.Tree).Set("a", "x") }
