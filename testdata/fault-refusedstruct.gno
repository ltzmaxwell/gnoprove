// On the base: INTERNAL: ... reads fields the file never declares: Pair_a,
// Pair_v. The struct is refused for its field v, its methods still read
// the fields (stdlibs/math/rand zipf.gno).
package demo

type Pair struct {
	a int
	v int
}

func (p *Pair) Sum() int { return p.a + p.v }
