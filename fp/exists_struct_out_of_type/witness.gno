package esoot

type P struct{ b uint8 }

/*@
pure func is(p P, n int) bool { p.b == n }
@*/

// @ requires is(P{n}, n)
// @ ensures  exists p P :: {is(p, n)} is(p, n)
func Same(n int) int { return n }
