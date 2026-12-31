package num

import (
	"gno.land/p/nt/avl/v0"
)

type L []*avl.Tree

type K struct{ l L }

func (l L) Keeper() *K { return &K{l} }

func (k *K) Put(a, b string) { k.l[0].Set(a, b) }
