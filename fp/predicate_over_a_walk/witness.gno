package predwalk

import "gno.land/p/nt/bptree/v0"

// @ use "bptree/set"

/*@
predicate P(x *T) { owns(x.N) && x.N == 0 }
@*/

type H interface{ Run() }

type T struct{ N int }

var kept *T

func Get() *T { return kept }

// @ requires h != nil
// @ ensures result == 0
func F(h H) int {
	tr := bptree.NewBPTree32()
	tr.Set("a", 1)
	x := &T{}
	kept = x
	// @ fold P(x)
	tr.IterateByOffset(0, 10, func(k string, v any) bool {
		h.Run()
		return true
	})
	// @ unfold P(x)
	return x.N
}
