// PKGPATH: gno.land/r/demo/callbackboundafteratab
package callbackboundafteratab

/*@
contract Cb(x int) int
  requires x >= 0
  ensures  result >= 0
@*/

// @ requires	f is Cb
// @ ensures result >= 0
func ap(f func(x int) int) int { return f(1) }

func bad(x int) int { return -5 }

// @ ensures result >= 0
func F(x int) int { return ap(bad) }
