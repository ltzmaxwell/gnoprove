package num

import (
	"gno.land/p/nt/bptree/v0"
)

type A [1]*bptree.BPTree

type K struct{ a A }

func (a A) Keeper() *K { return &K{a} }

func (k *K) Put(key string) { k.a[0].Set(key, nil) }
