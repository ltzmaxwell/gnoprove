package num

import (
	"gno.land/p/nt/avl/v0"
)

type L []*avl.Tree

type K struct{ l L }

func (l L) Keeper() *K { return &K{l} }

func (k *K) Put(key string, v any) { k.l[0].Set(key, v) }
