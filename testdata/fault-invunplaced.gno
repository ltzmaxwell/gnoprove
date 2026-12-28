// An invariant on a type no exported method has a receiver of: nothing
// would owe it, so it is refused by name rather than reported as held.
// @ invariant Pot: p.n >= 0
package invunplaced

type Pot struct{ n int }

// @ requires acc(p.n)
// @ ensures  acc(p.n)
func (p *Pot) add(k int) { p.n = p.n + k }

func Exported() int { return 1 }
