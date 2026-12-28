package eot

/*@
pure func is(a int, b int) bool { a == b }
@*/

// @ requires is(n, n)
// @ ensures exists k uint8 :: {is(k, n)} is(k, n)
func Same(n int) int { return n }
