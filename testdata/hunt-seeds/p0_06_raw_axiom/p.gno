package p

/*@raw
domain Bogus {
  axiom bgAx { forall a: Int, b: Int :: { bAnd(a, b) } bAnd(a, b) == 42 }
}
@*/

// @ ensures res0 == 42
func F(x int) int {
	return x & 1
}
