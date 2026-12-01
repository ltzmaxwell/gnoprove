// A genesis premise over what init already holds: P(x) grants x.n, which
// init owns in full after allocating x. Inhaled anyway, x.n would be held
// twice, the state inconsistent and val(x) >= 1 proved of nothing. init
// must FAIL on the guard instead.
// @ invariant P(x) && val(x) >= 1
package initvacuous

type T struct{ n int }

var x *T

/*@
predicate P(t *T) { acc(t.n) }

pure func val(t *T) int
  requires acc(P(t), wildcard)
{ unfolding acc(P(t), wildcard) in t.n }
@*/

func init() {
	x = &T{}
}

// @ ensures result >= 1
func Get() int {
	// @ unfold P(x)
	// @ after fold P(x)
	return x.n
}
