// A line directive shifts positions: the whole file is refused.
package x

type T struct{ n int }

// @ requires acc(t.n)
// @ ensures  acc(t.n) && t.n == 1
func set(t *T) {
//line other.gno:1:1
	t.n = 1
}

// @ ensures res0 == 2
func two() int { return /*line other.gno:9:9*/ 2 }
