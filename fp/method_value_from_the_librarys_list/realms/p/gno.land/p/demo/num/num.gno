package num

import (
	"gno.land/p/nt/avl/v0"
)

type L []*avl.Tree

func (l L) SetF() func(string, any) bool { return l[0].Set }
