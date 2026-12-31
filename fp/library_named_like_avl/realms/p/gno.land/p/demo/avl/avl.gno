package avl

type Tree struct{ n int }

type IterCbFn func(key string, value any) bool

func (t *Tree) Set(k string, v any) bool { return false }
func (t *Tree) Has(k string) bool        { return false }
