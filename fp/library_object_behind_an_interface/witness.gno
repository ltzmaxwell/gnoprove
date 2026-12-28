package lobai167

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

type setter interface{ Set(string, any) bool }

func put(s setter) { s.Set("a", "x") }

// @ ensures result != 2
func F() int {
	t := avl.NewTree()
	put(t)
	v := t.Get("a")
	if v == nil {
		return 0
	}
	if _, ok := v.(int64); ok {
		return 1
	}
	return 2
}
