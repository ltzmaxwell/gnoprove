package callbackmethodwritesapackagevariable

import "gno.land/p/nt/avl/v0"

type T struct{ n int }

// @ requires t != nil && owns(t.n)
// @ ensures  owns(t.n)
func (t *T) inc() { t.n = 5 }

var gt T

// @ ensures result
func T51() bool {
	gt = T{}
	a := gt.n
	t := avl.NewTree()
	t.Set("a", int64(1))
	t.Iterate("", "", func(k string, v any) bool {
		gt.inc()
		return false
	})
	return a == gt.n
}
