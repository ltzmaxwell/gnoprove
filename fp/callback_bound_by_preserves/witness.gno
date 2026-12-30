// PKGPATH: gno.land/r/demo/callbackboundbypreserves
package callbackboundbypreserves

/*@
contract Cb(x int) int
  requires x >= 0
  ensures  result >= 0
@*/

// @ preserves f is Cb
// @ ensures result >= 0
func ap(f func(x int) int) int { return f(1) }

func bad(x int) int { return -5 }

// @ ensures result >= 0
func F(x int) int { return ap(bad) }
